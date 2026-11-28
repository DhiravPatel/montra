package render

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
)

// imagePage draws an image scaled to fit the page below its caption.
func imagePage(e *textEngine, im Image, id int) string {
	maxW, maxH := pageW-2*margin, pageH-2*margin-2*lineH
	w, h := float64(max(im.Width, 1)), float64(max(im.Height, 1))
	scale := min(maxW/w, maxH/h)
	dw, dh := w*scale, h*scale
	x, y := margin+(maxW-dw)/2, pageH-margin-2*lineH-dh
	var c strings.Builder
	e.draw(&c, e.fit(im.Caption, maxW, 11, true), 11, margin, pageH-margin-lineH, 1, 0)
	fmt.Fprintf(&c, "q %.2f 0 0 %.2f %.2f %.2f cm /Im%d Do Q\n", dw, dh, x, y, id)
	return c.String()
}

// pdfName encodes a MIME type as a PDF name (application/pdf becomes
// application#2Fpdf).
func pdfName(mime string) string {
	if mime == "" {
		mime = "application/octet-stream"
	}
	var b strings.Builder
	for _, r := range mime {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '+' {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "#%02X", r&0xFF)
		}
	}
	return b.String()
}

// MaxPDFRows bounds PDF reports (larger exports should use CSV/XLSX).
const MaxPDFRows = 5000

const (
	pageW, pageH = 595.0, 842.0 // A4 in points
	margin       = 40.0
	bodySize     = 8.5
	lineH        = 11.5
)

// winAnsi maps a rune to a WinAnsiEncoding byte for PDF strings that are
// not drawn (attachment names in the name tree and file specification);
// unsupported characters become '?' and the rupee sign becomes "Rs". Drawn
// text uses the embedded Unicode fonts instead (text.go).
func winAnsi(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '₹':
			b.WriteString("Rs")
		case r == '€':
			b.WriteByte(0x80)
		case r == '–' || r == '—':
			b.WriteByte('-')
		case r == '‘' || r == '’':
			b.WriteByte('\'')
		case r == '“' || r == '”':
			b.WriteByte('"')
		case r == '•':
			b.WriteByte(0x95)
		case r < 0x20:
			b.WriteByte(' ')
		case r < 0x7F || (r >= 0xA0 && r <= 0xFF):
			b.WriteByte(byte(r))
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

func pdfEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`).Replace(winAnsi(s))
}

// pdfTextString is s as a UTF-16BE PDF text string (for /UF, which
// viewers show as the attachment's name).
func pdfTextString(s string) string {
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, c := range utf16.Encode([]rune(clean(s))) {
		fmt.Fprintf(&b, "%04X", c)
	}
	b.WriteString(">")
	return b.String()
}

type pdfLine struct {
	bold  bool
	size  float64
	cells []string
	cols  []float64 // x offsets
	right []bool
}

// PDF writes a paginated A4 report. Text is shaped and drawn with the
// embedded Noto Sans and Noto Sans Devanagari fonts (subset to the glyphs
// used), so Hindi, the rupee sign and other Unicode text print as typed;
// a character neither font has draws as the font's missing-glyph box but
// still extracts as itself.
func PDF(w io.Writer, d Document) error {
	if d.Rows() > MaxPDFRows {
		return fmt.Errorf("report has %d rows; PDF supports up to %d (use CSV or XLSX)", d.Rows(), MaxPDFRows)
	}
	e, err := newTextEngine()
	if err != nil {
		return err
	}
	var lines []pdfLine
	full := []float64{margin}
	lines = append(lines, pdfLine{bold: true, size: 14, cells: []string{d.Title}, cols: full, right: []bool{false}})
	for _, m := range d.Meta {
		lines = append(lines, pdfLine{size: bodySize, cells: []string{m.Key + ": " + m.Value}, cols: full, right: []bool{false}})
	}
	usable := pageW - 2*margin
	for _, s := range d.Sections {
		lines = append(lines, pdfLine{size: bodySize}) // spacer
		lines = append(lines, pdfLine{bold: true, size: 11, cells: []string{s.Title}, cols: full, right: []bool{false}})
		n := max(len(s.Columns), 1)
		cols := make([]float64, n)
		right := make([]bool, n)
		weight := func(i int) float64 {
			if i < len(s.Widths) && s.Widths[i] > 0 {
				return s.Widths[i]
			}
			return 1
		}
		var total float64
		for i := range cols {
			total += weight(i)
		}
		at := 0.0
		for i := range cols {
			cols[i] = margin + usable*at/total
			at += weight(i)
			if i < len(s.Columns) {
				k := s.Columns[i].Kind
				right[i] = k == Money || k == Number || k == Percent
			}
		}
		head := make([]string, n)
		for i, c := range s.Columns {
			head[i] = c.Title
		}
		lines = append(lines, pdfLine{bold: true, size: bodySize, cells: head, cols: cols, right: right})
		for _, r := range s.Rows {
			lines = append(lines, pdfLine{size: bodySize, cells: r, cols: cols, right: right})
		}
		for _, note := range s.Notes {
			lines = append(lines, pdfLine{size: bodySize, cells: []string{"Note: " + note}, cols: full, right: []bool{false}})
		}
	}
	usableH := pageH - 2*margin
	perPage := int(usableH / lineH)
	var pages []string
	for start := 0; start < len(lines); start += perPage {
		end := min(start+perPage, len(lines))
		var c strings.Builder
		if d.Watermark != "" {
			// Light grey, rotated 35 degrees, behind the text.
			c.WriteString("q 0.86 g\n")
			e.draw(&c, e.fit(d.Watermark, pageW, 30, true), 30, margin+40, pageH/3, 0.819, 0.574)
			c.WriteString("Q\n")
		}
		y := pageH - margin
		for _, l := range lines[start:end] {
			y -= lineH
			for i, txt := range l.cells {
				if i >= len(l.cols) || txt == "" {
					continue
				}
				width := pageW - margin - l.cols[i]
				if i+1 < len(l.cols) {
					width = l.cols[i+1] - l.cols[i] - 6
				}
				t := e.fit(txt, width, l.size, l.bold)
				x := l.cols[i]
				if i < len(l.right) && l.right[i] {
					x += width - t.widthAt(l.size)
				}
				e.draw(&c, t, l.size, x, y, 1, 0)
			}
		}
		footer := fmt.Sprintf("Page %d", len(pages)+1)
		if d.Watermark != "" {
			footer += " - " + d.Watermark
		}
		e.draw(&c, e.fit(footer, pageW-2*margin, 7, false), 7, margin, margin/2, 1, 0)
		pages = append(pages, c.String())
	}
	n := len(pages)
	imgContents := make([]string, len(d.Images))
	for i, im := range d.Images {
		imgContents[i] = imagePage(e, im, i+1)
	}
	// 1 catalog, 2 pages, then the fonts, then page/content pairs, then
	// page/content/image triples, then filespec/embedded-file pairs.
	fontBase := 3
	pageBase := fontBase + objsPerFont*len(e.usedFonts())
	imgBase := pageBase + 2*n
	attBase := imgBase + 3*len(d.Images)
	fonts := e.fontResources(fontBase)

	var buf bytes.Buffer
	offsets := []int{}
	obj := func(body string) {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	stream := func(dict string, data []byte) {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n<< %s /Length %d >>\nstream\n", len(offsets), dict, len(data))
		buf.Write(data)
		buf.WriteString("\nendstream\nendobj\n")
	}
	flate := func(dict string, data []byte) error {
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		if _, err := zw.Write(data); err != nil {
			return err
		}
		if err := zw.Close(); err != nil {
			return err
		}
		stream(strings.TrimSpace(dict+" /Filter /FlateDecode"), z.Bytes())
		return nil
	}
	buf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	catalog := "<< /Type /Catalog /Pages 2 0 R"
	if len(d.Attachments) > 0 {
		names := make([]string, len(d.Attachments))
		for i, a := range d.Attachments {
			names[i] = fmt.Sprintf("(%s) %d 0 R", pdfEscape(fmt.Sprintf("%03d %s", i+1, a.Name)), attBase+2*i)
		}
		catalog += fmt.Sprintf(" /Names << /EmbeddedFiles << /Names [%s] >> >> /PageMode /UseAttachments", strings.Join(names, " "))
	}
	obj(catalog + " >>")
	kids := make([]string, 0, n+len(d.Images))
	for i := range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", pageBase+2*i))
	}
	for i := range d.Images {
		kids = append(kids, fmt.Sprintf("%d 0 R", imgBase+3*i))
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(kids)))
	if err := e.writeFonts(fontBase, obj, flate); err != nil {
		return err
	}
	for i, content := range pages {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font %s >> /Contents %d 0 R >>",
			pageW, pageH, fonts, pageBase+2*i+1))
		if err := flate("", []byte(content)); err != nil {
			return err
		}
	}
	for i, im := range d.Images {
		contents, xobj := imgBase+3*i+1, imgBase+3*i+2
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font %s /XObject << /Im%d %d 0 R >> >> /Contents %d 0 R >>",
			pageW, pageH, fonts, i+1, xobj, contents))
		if err := flate("", []byte(imgContents[i])); err != nil {
			return err
		}
		stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode",
			im.Width, im.Height), im.JPEG)
	}
	for i, a := range d.Attachments {
		obj(fmt.Sprintf("<< /Type /Filespec /F (%s) /UF %s /EF << /F %d 0 R >> >>", pdfEscape(a.Name), pdfTextString(a.Name), attBase+2*i+1))
		stream("/Type /EmbeddedFile /Subtype /"+pdfName(a.MIME), a.Data)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	_, err = w.Write(buf.Bytes())
	return err
}
