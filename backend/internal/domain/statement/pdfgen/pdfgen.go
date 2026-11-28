// Package pdfgen writes small PDF files for tests of the statement PDF
// reader: text placed at page coordinates in Courier, optional Flate
// compression, image-only pages (a scanned statement) and RC4 40-bit
// encryption with a user password. It is a fixture generator (committed
// instead of binary fixtures) and is not used at runtime. Fixtures built
// with it hold only fictional names and amounts.
package pdfgen

import (
	"bytes"
	"compress/zlib"
	"crypto/md5" //nolint:gosec // PDF standard security handler (RFC-less legacy RC4/MD5), test fixtures only
	"crypto/rc4" //nolint:gosec // same: the PDF 1.4 encryption algorithm the reader under test must recognize
	"fmt"
	"strings"
)

// Page size (A4, points).
const (
	PageWidth  = 595.0
	PageHeight = 842.0
)

// Text is one string drawn at (X, Y) (baseline, points from the bottom
// left) in Size points of Courier. Only ASCII is representable.
type Text struct {
	X, Y, Size float64
	S          string
}

// Page is one page: text, or an image only (scanned style), with optional
// whitespace padding of the content stream (to build decompression tests).
type Page struct {
	Texts     []Text
	ImageOnly bool
	Padding   int
}

// Options shape the file.
type Options struct {
	Compress bool   // FlateDecode content streams
	Password string // user password: RC4 40-bit (PDF 1.4 standard security handler, R2)
	NoWidths bool   // omit the font's Widths array (glyph advances unknown to readers)
}

// Build writes the PDF.
func Build(pages []Page, opt Options) []byte {
	w := &writer{opt: opt, id: []byte("montra-pdfgen-fixture-id")}
	if opt.Password != "" {
		w.key = fileKey(opt.Password, w.id)
	}
	// Object numbers: 1 catalog, 2 pages, 3 font, 4 image (if any), then
	// page/content pairs, then the encryption dictionary.
	w.add(1, "<< /Type /Catalog /Pages 2 0 R >>")
	kids := make([]string, 0, len(pages))
	next := 5
	for i := range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", next+2*i))
	}
	w.add(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages)))
	font := "<< /Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding /WinAnsiEncoding"
	if !opt.NoWidths {
		font += " /FirstChar 32 /LastChar 126 /Widths [" + strings.TrimSpace(strings.Repeat("600 ", 95)) + "]"
	}
	w.add(3, font+" >>")
	w.addStream(4, "<< /Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 8", []byte{0, 255, 255, 0}, false)
	for i, p := range pages {
		pageNum, contentNum := next+2*i, next+2*i+1
		w.add(pageNum, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %g %g] /Resources << /Font << /F1 3 0 R >> /XObject << /Im1 4 0 R >> >> /Contents %d 0 R >>",
			PageWidth, PageHeight, contentNum))
		w.addStream(contentNum, "<<", content(p), opt.Compress)
	}
	encNum := next + 2*len(pages)
	trailerExtra := ""
	if opt.Password != "" {
		o := ownerEntry(opt.Password)
		u := userEntry(w.key)
		w.add(encNum, fmt.Sprintf("<< /Filter /Standard /V 1 /R 2 /Length 40 /P -1 /O <%x> /U <%x> >>", o, u))
		trailerExtra = fmt.Sprintf(" /Encrypt %d 0 R", encNum)
	}
	return w.finish(trailerExtra)
}

func content(p Page) []byte {
	var b bytes.Buffer
	if p.ImageOnly {
		b.WriteString("q 495 0 0 700 50 71 cm /Im1 Do Q\n")
	} else {
		b.WriteString("BT\n")
		for _, t := range p.Texts {
			size := t.Size
			if size <= 0 {
				size = 9
			}
			fmt.Fprintf(&b, "/F1 %g Tf 1 0 0 1 %.2f %.2f Tm (%s) Tj\n", size, t.X, t.Y, escape(t.S))
		}
		b.WriteString("ET\n")
	}
	if p.Padding > 0 {
		b.Write(bytes.Repeat([]byte(" "), p.Padding))
	}
	return b.Bytes()
}

func escape(s string) string {
	var sb strings.Builder
	for _, r := range s {
		switch {
		case r == '(' || r == ')' || r == '\\':
			sb.WriteByte('\\')
			sb.WriteRune(r)
		case r < 32 || r > 126:
			sb.WriteByte('?')
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

type writer struct {
	opt     Options
	id      []byte
	key     []byte
	objects map[int][]byte
	maxObj  int
}

func (w *writer) add(num int, body string) {
	if w.objects == nil {
		w.objects = map[int][]byte{}
	}
	w.objects[num] = []byte(body)
	w.maxObj = max(w.maxObj, num)
}

func (w *writer) addStream(num int, dict string, data []byte, compress bool) {
	filter := ""
	if compress {
		var zb bytes.Buffer
		zw := zlib.NewWriter(&zb)
		_, _ = zw.Write(data)
		_ = zw.Close()
		data, filter = zb.Bytes(), " /Filter /FlateDecode"
	}
	if w.key != nil {
		data = rc4Apply(objectKey(w.key, num, 0), data)
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s%s /Length %d >>\nstream\n", dict, filter, len(data))
	b.Write(data)
	b.WriteString("\nendstream")
	if w.objects == nil {
		w.objects = map[int][]byte{}
	}
	w.objects[num] = b.Bytes()
	w.maxObj = max(w.maxObj, num)
}

func (w *writer) finish(trailerExtra string) []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, w.maxObj+1)
	for n := 1; n <= w.maxObj; n++ {
		body, ok := w.objects[n]
		if !ok {
			continue
		}
		offsets[n] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n", n)
		out.Write(body)
		out.WriteString("\nendobj\n")
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", w.maxObj+1)
	for n := 1; n <= w.maxObj; n++ {
		if _, ok := w.objects[n]; ok {
			fmt.Fprintf(&out, "%010d 00000 n \n", offsets[n])
		} else {
			out.WriteString("0000000000 65535 f \n")
		}
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /ID [<%x> <%x>]%s >>\nstartxref\n%d\n%%%%EOF\n", w.maxObj+1, w.id, w.id, trailerExtra, xref)
	return out.Bytes()
}

// PDF 1.4 standard security handler, revision 2 (40-bit RC4).
var passwordPad = []byte{0x28, 0xBF, 0x4E, 0x5E, 0x4E, 0x75, 0x8A, 0x41, 0x64, 0x00, 0x4E, 0x56, 0xFF, 0xFA, 0x01, 0x08,
	0x2E, 0x2E, 0x00, 0xB6, 0xD0, 0x68, 0x3E, 0x80, 0x2F, 0x0C, 0xA9, 0xFE, 0x64, 0x53, 0x69, 0x7A}

func padded(pw string) []byte {
	b := append([]byte(pw), passwordPad...)
	return b[:32]
}

// ownerEntry (algorithm 3) uses the same password as owner and user.
func ownerEntry(pw string) []byte {
	h := md5.Sum(padded(pw)) //nolint:gosec
	return rc4Apply(h[:5], padded(pw))
}

// fileKey (algorithm 2): MD5(padded user password + O + P + ID)[:5].
func fileKey(pw string, id []byte) []byte {
	h := md5.New() //nolint:gosec
	h.Write(padded(pw))
	h.Write(ownerEntry(pw))
	h.Write([]byte{0xff, 0xff, 0xff, 0xff}) // P = -1
	h.Write(id)
	return h.Sum(nil)[:5]
}

// userEntry (algorithm 4): RC4(key, pad).
func userEntry(key []byte) []byte { return rc4Apply(key, passwordPad) }

// objectKey (algorithm 1): MD5(key + object number (3 bytes LE) + generation (2 bytes LE))[:n+5].
func objectKey(key []byte, num, gen int) []byte {
	h := md5.New() //nolint:gosec
	h.Write(key)
	h.Write([]byte{byte(num), byte(num >> 8), byte(num >> 16), byte(gen), byte(gen >> 8)})
	return h.Sum(nil)[:min(len(key)+5, 16)]
}

func rc4Apply(key, data []byte) []byte {
	c, err := rc4.NewCipher(key) //nolint:gosec
	if err != nil {
		panic(err)
	}
	out := make([]byte, len(data))
	c.XORKeyStream(out, data)
	return out
}

// ---------------------------------------------------------------- layout

// Column places a table column: X is its left edge, or its right edge when
// Right (amounts). Width bounds the text; longer cells wrap onto further
// lines (like a narration column).
type Column struct {
	X     float64
	Right bool
	Width float64
}

// Layout shapes a statement table rendering.
type Layout struct {
	FontSize    float64  // default 9
	LineGap     float64  // default 11
	RowsPerPage int      // default 38 (transaction rows; wrapped lines count)
	Title       []string // lines above the table on the first page (bank name, account, period)
	Footer      bool     // "Page n of m" at the bottom of each page
	// HeaderBelow holds words rendered on a second header line under the
	// matching header cell ("Amt." below "Withdrawal"); empty strings skip.
	HeaderBelow []string
}

// Statement renders a header and rows across pages (header repeated on
// each page) and returns the pages for Build.
func Statement(cols []Column, header []string, rows [][]string, lay Layout) []Page {
	size := lay.FontSize
	if size <= 0 {
		size = 9
	}
	gap := lay.LineGap
	if gap <= 0 {
		gap = 11
	}
	perPage := lay.RowsPerPage
	if perPage <= 0 {
		perPage = 38
	}
	charW := 0.6 * size
	place := func(col Column, y float64, s string) Text {
		x := col.X
		if col.Right {
			x = col.X - float64(len(s))*charW
		}
		return Text{X: x, Y: y, Size: size, S: s}
	}
	wrap := func(col Column, s string) []string {
		maxChars := int(col.Width / charW)
		if col.Width <= 0 || len(s) <= maxChars || maxChars < 4 {
			return []string{s}
		}
		var out []string
		for len(s) > maxChars {
			cut := strings.LastIndex(s[:maxChars], " ")
			if cut < maxChars/2 {
				cut = maxChars
			}
			out = append(out, strings.TrimSpace(s[:cut]))
			s = strings.TrimSpace(s[cut:])
		}
		if s != "" {
			out = append(out, s)
		}
		return out
	}
	var pages []Page
	var page Page
	y := PageHeight
	lines := 0
	newPage := func(first bool) {
		page = Page{}
		y = PageHeight - 60
		if first {
			for _, t := range lay.Title {
				page.Texts = append(page.Texts, Text{X: 40, Y: y, Size: size + 2, S: t})
				y -= gap + 3
			}
			y -= 14
		}
		for i, h := range header {
			if i < len(cols) {
				page.Texts = append(page.Texts, place(cols[i], y, h))
			}
		}
		if len(lay.HeaderBelow) > 0 {
			y -= gap
			for i, h := range lay.HeaderBelow {
				if i < len(cols) && h != "" {
					page.Texts = append(page.Texts, place(cols[i], y, h))
				}
			}
		}
		y -= gap * 1.6
		lines = 0
	}
	endPage := func() {
		pages = append(pages, page)
	}
	newPage(true)
	for _, r := range rows {
		height := 1
		cells := make([][]string, len(r))
		for i, c := range r {
			if i < len(cols) {
				cells[i] = wrap(cols[i], c)
				height = max(height, len(cells[i]))
			}
		}
		if lines+height > perPage {
			endPage()
			newPage(false)
		}
		for i, parts := range cells {
			for k, s := range parts {
				page.Texts = append(page.Texts, place(cols[i], y-float64(k)*gap, s))
			}
		}
		y -= float64(height) * gap
		lines += height
	}
	endPage()
	if lay.Footer {
		for i := range pages {
			pages[i].Texts = append(pages[i].Texts, Text{X: PageWidth/2 - 30, Y: 40, Size: size - 1, S: fmt.Sprintf("Page %d of %d", i+1, len(pages))})
		}
	}
	return pages
}
