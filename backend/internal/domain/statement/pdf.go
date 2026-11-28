package statement

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
)

// PDFParserVersion is stored on batches read from a PDF's text layer.
const PDFParserVersion = "pdf-text-1"

// Mapping note codes of the PDF text-layer reader.
const (
	NotePDFTextLayer                = "pdf_text_layer"
	NotePDFTableDetectedByHeader    = "pdf_table_detected_by_header" // params: header_page
	NotePDFRowsJoined               = "pdf_rows_joined"              // params: joined_lines
	NotePDFBalanceColumnUsedForSign = "pdf_balance_column_used_for_sign"
	NotePDFCreditSuffixUsedForSign  = "pdf_credit_suffix_used_for_sign" //nolint:gosec // a mapping note code, not a credential
)

// PDF-specific parse error codes (besides malformed and too_large):
// pdf_encrypted, pdf_no_text_layer, pdf_table_not_found, pdf_too_many_pages.

// PDF text extraction uses github.com/ledongthuc/pdf (a maintained fork of
// rsc.io/pdf, BSD-3-Clause, pure Go, standard library only): it yields each
// glyph with its page position, which this file clusters into rows and
// columns. Nothing is rendered and no OCR happens: a scanned PDF has no
// text layer and is refused honestly.

// glyph is one drawn character with its baseline position and advance.
type glyph struct {
	x, y, w, size float64
	s             string
}

// fragment is a run of glyphs with no visible gap: a word, or a cell.
type fragment struct {
	glyphs []glyph
	x0, x1 float64
}

func (f fragment) text() string {
	var sb strings.Builder
	for _, g := range f.glyphs {
		sb.WriteString(g.s)
	}
	return strings.Join(strings.Fields(sb.String()), " ")
}

func (f fragment) size() float64 {
	if len(f.glyphs) == 0 {
		return 10
	}
	return f.glyphs[0].size
}

// textLine is the fragments sharing one baseline, left to right.
type textLine struct {
	y     float64
	frags []fragment
}

type pdfPage struct {
	lines []textLine // top to bottom
}

// pdfInflateGuard inflates every FlateDecode stream of the raw file with a
// running cap, so a decompression bomb is refused before the reader
// expands it. Streams that are not zlib data (images, encrypted content)
// are skipped.
func pdfInflateGuard(data []byte, maxOut int64) error {
	var total int64
	idx := 0
	for idx < len(data) {
		i := bytes.Index(data[idx:], []byte("stream"))
		if i < 0 {
			break
		}
		start := idx + i + len("stream")
		if start < len(data) && data[start] == '\r' {
			start++
		}
		if start < len(data) && data[start] == '\n' {
			start++
		}
		end := bytes.Index(data[start:], []byte("endstream"))
		if end < 0 {
			break
		}
		raw := data[start : start+end]
		idx = start + end + len("endstream")
		if len(raw) < 2 || raw[0]&0x0f != 8 || (uint16(raw[0])<<8|uint16(raw[1]))%31 != 0 {
			continue // not a zlib stream
		}
		zr, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			continue
		}
		n, _ := io.Copy(io.Discard, io.LimitReader(zr, maxOut-total+1))
		_ = zr.Close()
		total += n
		if total > maxOut {
			return fail("too_large", "The PDF expands to more data than allowed (%d MB).", maxOut>>20)
		}
	}
	return nil
}

// extractPDF returns the positioned text of every page, or a coded error.
func extractPDF(data []byte, lim Limits) ([]pdfPage, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, fail("malformed", "This is not a PDF file.")
	}
	if err := pdfInflateGuard(data, lim.MaxPDFUncompressed); err != nil {
		return nil, err
	}
	r, err := openPDF(data)
	if err != nil {
		return nil, err
	}
	var n int
	if perr := protect(func() { n = r.NumPage() }); perr != nil {
		return nil, fail("malformed", "The PDF's page tree could not be read.")
	}
	if n <= 0 {
		return nil, fail("malformed", "The PDF has no pages.")
	}
	if n > lim.MaxPDFPages {
		return nil, fail("pdf_too_many_pages", "The PDF has %d pages; statements may have at most %d. Export a shorter period.", n, lim.MaxPDFPages)
	}
	type result struct {
		pages []pdfPage
		err   error
	}
	done := make(chan result, 1)
	go func() {
		pages, err := extractPages(r, n, lim)
		done <- result{pages, err}
	}()
	timeout := lim.PDFTimeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	select {
	case res := <-done:
		return res.pages, res.err
	case <-time.After(timeout):
		return nil, fail("too_large", "The PDF took too long to read. Export a shorter period or a CSV/XLSX statement.")
	}
}

// openPDF opens the reader, distinguishing password-protected files.
func openPDF(data []byte) (*pdf.Reader, error) {
	var r *pdf.Reader
	var err error
	if perr := protect(func() { r, err = pdf.NewReader(bytes.NewReader(data), int64(len(data))) }); perr != nil {
		err = perr
	}
	if err == nil {
		return r, nil
	}
	if errors.Is(err, pdf.ErrInvalidPassword) || (bytes.Contains(data, []byte("/Encrypt")) && strings.Contains(err.Error(), "encrypt")) {
		return nil, fail("pdf_encrypted", "This PDF is password-protected. Montra does not take PDF passwords: open it in a PDF viewer, "+
			"save an unprotected copy, or download the statement without a password from your bank's net banking.")
	}
	return nil, fail("malformed", "The PDF could not be opened: its structure is damaged or unsupported.")
}

// protect runs fn, turning a panic (the reader's way of reporting damaged
// files) into an error.
func protect(fn func()) (err error) {
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("pdf: %v", x)
		}
	}()
	fn()
	return nil
}

func extractPages(r *pdf.Reader, n int, lim Limits) ([]pdfPage, error) {
	pages := make([]pdfPage, 0, n)
	glyphs, failed := 0, 0
	for i := 1; i <= n; i++ {
		var content pdf.Content
		if perr := protect(func() {
			p := r.Page(i)
			if !p.V.IsNull() {
				content = p.Content()
			}
		}); perr != nil {
			failed++
			continue
		}
		gs := make([]glyph, 0, len(content.Text))
		for _, t := range content.Text {
			if t.S == "" || t.FontSize <= 0 || math.IsNaN(t.X) || math.IsNaN(t.Y) || math.IsInf(t.X, 0) || math.IsInf(t.Y, 0) {
				continue
			}
			gs = append(gs, glyph{x: t.X, y: t.Y, w: math.Max(t.W, 0), size: math.Abs(t.FontSize), s: t.S})
		}
		glyphs += len(gs)
		if glyphs > lim.MaxPDFGlyphs {
			return nil, fail("too_large", "The PDF holds more text than a statement; export a shorter period.")
		}
		pages = append(pages, pdfPage{lines: buildLines(gs)})
	}
	if glyphs == 0 {
		if failed > 0 {
			return nil, fail("malformed", "The PDF's pages could not be read.")
		}
		return nil, fail("pdf_no_text_layer", "This PDF has no text layer (it is a scanned image), so its rows cannot be read. "+
			"Download a text-based statement from your bank's net banking (or export CSV/XLSX), or ask the owner to turn on AI reading.")
	}
	return pages, nil
}

// buildLines clusters glyphs into baselines (by y) and fragments (by x gaps).
func buildLines(gs []glyph) []textLine {
	if len(gs) == 0 {
		return nil
	}
	sort.SliceStable(gs, func(i, j int) bool { return gs[i].y > gs[j].y })
	var lines []textLine
	var cur []glyph
	flush := func() {
		if len(cur) > 0 {
			lines = append(lines, textLine{y: cur[0].y, frags: splitFragments(cur)})
		}
		cur = nil
	}
	for _, g := range gs {
		if len(cur) > 0 && math.Abs(g.y-cur[0].y) > math.Max(1.5, 0.45*math.Min(g.size, cur[0].size)) {
			flush()
		}
		cur = append(cur, g)
	}
	flush()
	return lines
}

// splitFragments orders a line's glyphs left to right and breaks it at
// visible gaps (more than ~half a character) or at runs of two spaces.
func splitFragments(gs []glyph) []fragment {
	sort.SliceStable(gs, func(i, j int) bool { return gs[i].x < gs[j].x })
	var out []fragment
	var cur []glyph
	spaces := 0
	flush := func() {
		f := makeFragment(cur)
		if f.text() != "" {
			out = append(out, f)
		}
		cur, spaces = nil, 0
	}
	for i, g := range gs {
		if len(cur) > 0 {
			prev := cur[len(cur)-1]
			gap := g.x - (prev.x + prev.w)
			if gap > 0.55*math.Min(g.size, prev.size) || (spaces >= 2 && strings.TrimSpace(g.s) != "") {
				flush()
			}
		}
		if strings.TrimSpace(g.s) == "" {
			spaces++
		} else {
			spaces = 0
		}
		cur = append(cur, g)
		if i == len(gs)-1 {
			flush()
		}
	}
	return out
}

func makeFragment(gs []glyph) fragment {
	f := fragment{glyphs: gs}
	if len(gs) == 0 {
		return f
	}
	f.x0, f.x1 = gs[0].x, gs[0].x
	for _, g := range gs {
		f.x0 = math.Min(f.x0, g.x)
		f.x1 = math.Max(f.x1, g.x+g.w)
	}
	// Fonts without a Widths array give every glyph the same position:
	// estimate the run's width from its length.
	if n := len([]rune(f.text())); n > 0 && f.x1-f.x0 < 0.3*gs[0].size*float64(n) {
		f.x1 = f.x0 + 0.5*gs[0].size*float64(n)
	}
	return f
}

// Column classes recognized in a statement header.
const (
	colDate      = "date"
	colValueDate = "value_date"
	colDesc      = "description"
	colRef       = "reference"
	colDebit     = "debit"
	colCredit    = "credit"
	colAmount    = "amount"
	colBalance   = "balance"
	colIndicator = "indicator"
	colOther     = ""
)

// headerClass classifies a header cell by its words.
func headerClass(text string) string {
	n := strings.ToLower(strings.Join(strings.Fields(text), " "))
	switch {
	case n == "":
		return colOther
	case has(n, "dr/cr", "cr/dr", "dr / cr", "cr / dr", "dr./cr.") || n == "type" || n == "txn type" || n == "d/c":
		return colIndicator
	case has(n, "value date", "value dt", "val date", "val dt"):
		return colValueDate
	case has(n, "date") || n == "dt" || strings.HasSuffix(n, " dt") || strings.HasSuffix(n, " dt."):
		return colDate
	case has(n, "balance") || n == "bal" || n == "bal." || strings.HasPrefix(n, "bal "):
		return colBalance
	case has(n, "debit", "withdrawal", "withdrawl", "paid out", "money out", "dr amount", "dr amt") || n == "dr" || n == "dr." || strings.HasPrefix(n, "dr "): //nolint:misspell // some banks print "Withdrawl"
		return colDebit
	case has(n, "credit", "deposit", "paid in", "money in", "cr amount", "cr amt") || n == "cr" || n == "cr." || strings.HasPrefix(n, "cr "):
		return colCredit
	case has(n, "amount", "amt"):
		return colAmount
	case has(n, "narration", "description", "particulars", "details", "remarks", "payee", "memo", "merchant", "transaction remarks", "narrative"):
		return colDesc
	case has(n, "ref", "chq", "cheque", "utr", "txn id", "transaction id", "instrument"):
		return colRef
	}
	return colOther
}

var (
	amountRe = regexp.MustCompile(`^[-(]?\s*(?:Rs\.?|INR|₹)?\s*\d[\d,]*(?:\.\d{1,2})?\s*\)?-?\s*(?:[DdCc][Rr])?\.?$`)
	noiseRe  = regexp.MustCompile(`(?i)^(page\s*\d+(\s*(of|/)\s*\d+)?|\(?continued\)?.*|\*+|-+|_+)$`)
)

func looksAmount(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && s != "-" && amountRe.MatchString(s)
}

func looksDate(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for _, f := range DateFormats {
		if _, ok := ParseDate(s, f); ok {
			return true
		}
	}
	return false
}

// column is a header cell with the x-range of its text.
type column struct {
	name   string
	class  string
	x0, x1 float64
}

// detectHeader reports whether the line is a statement table header:
// a date column, a money column and at least three recognized cells,
// with no values that look like data.
func detectHeader(l textLine) ([]column, bool) {
	var cols []column
	dates, money, known := 0, 0, 0
	for _, f := range l.frags {
		t := f.text()
		if looksAmount(t) || looksDate(t) {
			return nil, false
		}
		c := column{name: t, class: headerClass(t), x0: f.x0, x1: f.x1}
		switch c.class {
		case colDate, colValueDate:
			dates++
		case colDebit, colCredit, colAmount:
			money++
		}
		if c.class != colOther {
			known++
		}
		cols = append(cols, c)
	}
	return cols, dates >= 1 && money >= 1 && known >= 3 && len(cols) >= 3
}

// mergeHeaderLine folds a neighbouring line of wrapped heading words
// ("Amt.", "Balance") into the header's columns. It reports whether it
// merged.
func mergeHeaderLine(cols []column, l textLine, before bool) bool {
	if len(l.frags) == 0 {
		return false
	}
	for _, f := range l.frags {
		t := f.text()
		maxLen := 24
		if before {
			maxLen = 16 // "Txn", "Chq./Ref." above the header, never a title line
		}
		if looksAmount(t) || looksDate(t) || len(t) > maxLen || strings.ContainsAny(t, ":#") {
			return false
		}
		if bestOverlap(cols, f.x0, f.x1) < 0 {
			return false
		}
	}
	for _, f := range l.frags {
		i := bestOverlap(cols, f.x0, f.x1)
		if before {
			cols[i].name = f.text() + " " + cols[i].name
		} else {
			cols[i].name += " " + f.text()
		}
		cols[i].x0, cols[i].x1 = math.Min(cols[i].x0, f.x0), math.Max(cols[i].x1, f.x1)
		cols[i].class = headerClass(cols[i].name)
	}
	return true
}

// bestOverlap returns the column whose text range overlaps [x0,x1] most
// (or is nearest when none overlaps, within half a column gap); -1 when
// the range is far from every column.
func bestOverlap(cols []column, x0, x1 float64) int {
	best, bestV := -1, 0.0
	for i, c := range cols {
		if v := math.Min(x1, c.x1) - math.Max(x0, c.x0); v > bestV {
			best, bestV = i, v
		}
	}
	if best >= 0 {
		return best
	}
	mid := (x0 + x1) / 2
	bestD := math.Inf(1)
	for i, c := range cols {
		d := math.Abs(mid - (c.x0+c.x1)/2)
		if d < bestD {
			best, bestD = i, d
		}
	}
	if best >= 0 && bestD > 120 {
		return -1
	}
	return best
}

// regions are the column boundaries: midpoints between neighbouring
// header cells, open at both ends.
func regions(cols []column) [][2]float64 {
	out := make([][2]float64, len(cols))
	for i := range cols {
		lo, hi := math.Inf(-1), math.Inf(1)
		if i > 0 {
			lo = (cols[i-1].x1 + cols[i].x0) / 2
		}
		if i < len(cols)-1 {
			hi = (cols[i].x1 + cols[i+1].x0) / 2
		}
		out[i] = [2]float64{lo, hi}
	}
	return out
}

// assignCells places a line's fragments into header columns by overlap,
// splitting a fragment at a space when it clearly straddles a boundary
// (a long narration running into the next column).
func assignCells(regs [][2]float64, l textLine) []string {
	cells := make([][]string, len(regs))
	var place func(f fragment, depth int)
	place = func(f fragment, depth int) {
		best, bestV := 0, math.Inf(-1)
		for i, r := range regs {
			v := math.Min(f.x1, r[1]) - math.Max(f.x0, r[0])
			if v > bestV {
				best, bestV = i, v
			}
		}
		width := f.x1 - f.x0
		if depth < 3 && width > 0 && bestV < 0.8*width {
			// Which boundary does it cross? Split at the space nearest to it.
			r := regs[best]
			boundary := r[1]
			if f.x0 < r[0] && r[0] > math.Inf(-1) {
				boundary = r[0]
			}
			if !math.IsInf(boundary, 0) {
				if a, b, ok := splitAt(f, boundary); ok {
					place(a, depth+1)
					place(b, depth+1)
					return
				}
			}
		}
		if t := f.text(); t != "" {
			cells[best] = append(cells[best], t)
		}
	}
	for _, f := range l.frags {
		place(f, 0)
	}
	out := make([]string, len(regs))
	for i, c := range cells {
		out[i] = strings.Join(c, " ")
	}
	return out
}

// splitAt divides a fragment at the space (or glyph gap) nearest to x.
func splitAt(f fragment, x float64) (fragment, fragment, bool) {
	best, bestD := -1, math.Inf(1)
	for i := 1; i < len(f.glyphs); i++ {
		prev, g := f.glyphs[i-1], f.glyphs[i]
		// A space, or any positive gap: glyphs of one string touch exactly,
		// so even a hair's gap marks where two cells were drawn separately.
		isSpace := strings.TrimSpace(prev.s) == "" || strings.TrimSpace(g.s) == ""
		gap := g.x - (prev.x + prev.w)
		if !isSpace && gap <= 0.04*g.size {
			continue
		}
		if d := math.Abs(g.x - x); d < bestD {
			best, bestD = i, d
		}
	}
	if best < 0 || bestD > 4*f.size() {
		return fragment{}, fragment{}, false
	}
	a, b := makeFragment(f.glyphs[:best]), makeFragment(f.glyphs[best:])
	if a.text() == "" || b.text() == "" {
		return fragment{}, fragment{}, false
	}
	return a, b, true
}

// pdfTable is the reconstructed statement table before it becomes a Table.
type pdfTable struct {
	cols       []column
	rows       [][]string
	headerPage int
	joined     int
}

func classIndex(cols []column, classes ...string) int {
	for _, want := range classes {
		for i, c := range cols {
			if c.class == want {
				return i
			}
		}
	}
	return -1
}

// regionsFromData widens the header cells with the data that clearly sits
// under them (left-aligned text grows to the right of a short heading,
// right-aligned numbers grow to its left), then returns the column
// boundaries: midpoints between neighbouring extents, or between the
// headings when extents overlap.
func regionsFromData(cols []column, lines []textLine) (regs, ext [][2]float64) {
	base := regions(cols)
	ext = make([][2]float64, len(cols))
	for i, c := range cols {
		ext[i] = [2]float64{c.x0, c.x1}
	}
	for _, l := range lines {
		if isNoise(l) {
			continue
		}
		for _, f := range l.frags {
			best, bestV := -1, 0.0
			for i, r := range base {
				if v := math.Min(f.x1, r[1]) - math.Max(f.x0, r[0]); v > bestV {
					best, bestV = i, v
				}
			}
			if best >= 0 && bestV >= 0.6*(f.x1-f.x0) {
				ext[best] = [2]float64{math.Min(ext[best][0], f.x0), math.Max(ext[best][1], f.x1)}
			}
		}
	}
	regs = make([][2]float64, len(cols))
	for i := range cols {
		lo, hi := math.Inf(-1), math.Inf(1)
		if i > 0 {
			lo = (ext[i-1][1] + ext[i][0]) / 2
			if ext[i-1][1] > ext[i][0] {
				lo = base[i][0]
			}
		}
		if i < len(cols)-1 {
			hi = (ext[i][1] + ext[i+1][0]) / 2
			if ext[i][1] > ext[i+1][0] {
				hi = base[i][1]
			}
		}
		regs[i] = [2]float64{lo, hi}
	}
	return regs, ext
}

// isNoise is a page footer or rule ("Page 1 of 3", "continued").
func isNoise(l textLine) bool {
	return len(l.frags) == 1 && noiseRe.MatchString(l.frags[0].text())
}

// reconstruct finds the table header and builds rows: a line with a date
// starts a row, text-only lines close below it are wrapped narration, and
// lines with amounts but no date (opening balance, totals) are rows of
// their own so nothing is dropped silently. A page repeats the header or
// continues the previous page's columns.
func reconstruct(pages []pdfPage, lim Limits) (*pdfTable, error) {
	var tbl *pdfTable
	for pi, page := range pages {
		// Pass 1: the page's header (new or repeated) and its data lines.
		var data []textLine
		skip := -1
		for li, l := range page.lines {
			if li <= skip {
				continue
			}
			cols, ok := detectHeader(l)
			if !ok {
				if tbl != nil {
					data = append(data, l)
				}
				continue
			}
			size := l.frags[0].size()
			if li+1 < len(page.lines) && page.lines[li+1].y > l.y-2.2*size && mergeHeaderLine(cols, page.lines[li+1], false) {
				skip = li + 1
			}
			if tbl == nil && li > 0 && page.lines[li-1].y < l.y+2.2*size {
				mergeHeaderLine(cols, page.lines[li-1], true)
			}
			switch {
			case tbl == nil:
				tbl = &pdfTable{cols: cols, headerPage: pi + 1}
			case len(cols) != len(tbl.cols):
				continue // another table (a summary): keep the first layout
			default:
				tbl.cols = cols // repeated header: refresh positions
			}
			data = nil // text above the header is not table data
		}
		if tbl == nil {
			continue
		}
		regs, _ := regionsFromData(tbl.cols, data)
		dateIdx := classIndex(tbl.cols, colDate, colValueDate)
		var moneyIdx []int
		for i, c := range tbl.cols {
			if c.class == colDebit || c.class == colCredit || c.class == colAmount || c.class == colBalance {
				moneyIdx = append(moneyIdx, i)
			}
		}
		// Pass 2: rows.
		var cur []string
		var lastY, lastSize float64
		for _, l := range data {
			if isNoise(l) {
				continue
			}
			if len(tbl.rows) >= lim.MaxRows {
				return nil, fail("too_many_rows", "Files may have at most %d rows; split the statement into smaller periods.", lim.MaxRows)
			}
			cells := assignCells(regs, l)
			hasDate := dateIdx >= 0 && looksDate(cells[dateIdx])
			// A dateless line is a row of its own only with a money value
			// (decimals or grouping), so "Account No 123456" never becomes one.
			hasMoney, conflict := false, false
			for _, i := range moneyIdx {
				if looksAmount(cells[i]) {
					if cur != nil && cur[i] != "" {
						conflict = true
					}
					if strings.ContainsAny(cells[i], ".,") {
						hasMoney = true
					}
				}
			}
			size := l.frags[0].size()
			near := cur != nil && lastY-l.y < 2.6*math.Max(size, lastSize)
			switch {
			case hasDate || (cur == nil && hasMoney):
				cur = cells
				tbl.rows = append(tbl.rows, cur)
			case near && !conflict && (!hasMoney || dateIdx < 0 || cells[dateIdx] == ""):
				// Wrapped lines are joined with a space: whether a bank broke
				// a word or dropped a space at the line end is not knowable.
				for i, v := range cells {
					if v == "" {
						continue
					}
					if cur[i] == "" {
						cur[i] = v
					} else {
						cur[i] += " " + v
					}
				}
				tbl.joined++
			case hasMoney:
				cur = cells
				tbl.rows = append(tbl.rows, cur)
			default:
				// Text far below the last row (footers, notes): not part of the table.
			}
			lastY, lastSize = l.y, size
		}
	}
	if tbl == nil {
		return nil, fail("pdf_table_not_found", "No transaction table was found in the PDF's text: its column headings (date, description, "+
			"withdrawal/debit, deposit/credit, balance) were not recognized. Export CSV or XLSX from your bank instead.")
	}
	if len(tbl.rows) == 0 {
		return nil, fail("empty", "The statement table has no transaction rows.")
	}
	return tbl, nil
}

// minorOf parses a statement amount for sign derivation (two decimals),
// returning its signed minor value: Dr, parentheses or a minus are negative.
func minorOf(s string) (int64, bool) {
	v := strings.TrimSpace(s)
	if v == "" {
		return 0, false
	}
	neg := false
	up := strings.ToUpper(v)
	switch {
	case strings.HasSuffix(up, "DR"), strings.HasSuffix(up, "DR."):
		neg, v = true, strings.TrimRight(v[:strings.LastIndex(up, "DR")], " ")
	case strings.HasSuffix(up, "CR"), strings.HasSuffix(up, "CR."):
		v = strings.TrimRight(v[:strings.LastIndex(up, "CR")], " ")
	}
	if strings.HasPrefix(v, "(") && strings.HasSuffix(v, ")") {
		neg, v = true, v[1:len(v)-1]
	}
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "-") {
		neg, v = !neg, v[1:]
	}
	v = strings.TrimSuffix(strings.TrimSpace(v), "-")
	var digits strings.Builder
	decimals := -1
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
			if decimals >= 0 {
				decimals++
			}
		case r == '.':
			if digits.Len() == 0 {
				continue // "Rs." before the number
			}
			if decimals >= 0 {
				return 0, false
			}
			decimals = 0
		case r == ',' || r == ' ' || r == '₹' || r == 'R' || r == 's' || r == 'I' || r == 'N':
		default:
			return 0, false
		}
	}
	if decimals > 2 || digits.Len() == 0 || digits.Len() > 17 {
		return 0, false
	}
	n, err := strconv.ParseInt(digits.String(), 10, 64)
	if err != nil {
		return 0, false
	}
	for d := max(decimals, 0); d < 2; d++ {
		n *= 10
	}
	if neg {
		n = -n
	}
	return n, true
}

// deriveSigns handles single-amount tables without an explicit direction:
// Cr suffixes mark money in (the rest is money out), or, failing that,
// the running balance says which way each amount went.
func deriveSigns(tbl *pdfTable, t *Table) {
	amt := classIndex(tbl.cols, colAmount)
	if amt < 0 || classIndex(tbl.cols, colDebit) >= 0 || classIndex(tbl.cols, colCredit) >= 0 || classIndex(tbl.cols, colIndicator) >= 0 {
		return
	}
	cr, dr, signed := 0, 0, 0
	for _, r := range tbl.rows {
		if amt >= len(r) {
			continue
		}
		up := strings.ToUpper(strings.TrimSpace(r[amt]))
		switch {
		case strings.HasSuffix(up, "CR"), strings.HasSuffix(up, "CR."):
			cr++
		case strings.HasSuffix(up, "DR"), strings.HasSuffix(up, "DR."):
			dr++
		case strings.HasPrefix(up, "-"), strings.HasPrefix(up, "("), strings.HasSuffix(up, "-"):
			signed++
		}
	}
	if dr > 0 {
		return // explicit Dr/Cr marks on every side: ParseAmount reads them
	}
	if cr > 0 {
		// Cr marks money in; plain amounts are money out (card purchases),
		// and a bracketed or negative amount is a reversal (money in).
		t.SignHint = SignPositiveIsOutflow
		t.Notes = append(t.Notes, Note{Code: NotePDFCreditSuffixUsedForSign,
			Text: "Amounts marked Cr were treated as money in and all other amounts as money out."})
		return
	}
	bal := classIndex(tbl.cols, colBalance)
	if bal < 0 || signed > 0 {
		return
	}
	// Chronological direction from the first and last dated rows.
	dateIdx := classIndex(tbl.cols, colDate, colValueDate)
	var first, last time.Time
	for _, r := range tbl.rows {
		if dateIdx < 0 || dateIdx >= len(r) {
			continue
		}
		for _, f := range DateFormats {
			if d, ok := ParseDate(r[dateIdx], f); ok {
				if first.IsZero() {
					first = d
				}
				last = d
				break
			}
		}
	}
	descending := !first.IsZero() && last.Before(first)
	changed, unsigned := 0, 0
	for i := range tbl.rows {
		if amt >= len(tbl.rows[i]) {
			continue
		}
		a, okA := minorOf(tbl.rows[i][amt])
		if !okA || a <= 0 {
			continue
		}
		prev := i - 1
		if descending {
			prev = i + 1
		}
		known := false
		if prev >= 0 && prev < len(tbl.rows) && bal < len(tbl.rows[i]) && bal < len(tbl.rows[prev]) {
			b1, okB1 := minorOf(tbl.rows[prev][bal])
			b2, okB2 := minorOf(tbl.rows[i][bal])
			switch delta := b2 - b1; {
			case okB1 && okB2 && delta == -a:
				tbl.rows[i][amt] = "-" + strings.TrimSpace(tbl.rows[i][amt])
				known = true
				changed++
			case okB1 && okB2 && delta == a:
				known = true
			}
		}
		if !known {
			unsigned++ // the first row without an opening balance, or a balance that does not follow
		}
	}
	if changed > 0 {
		text := "Amounts carry no Dr/Cr marks, so money out was worked out from the running balance (shown with a minus)."
		if unsigned > 0 {
			text += fmt.Sprintf(" %d row(s) could not be checked this way and show as money in: check them.", unsigned)
		}
		t.Notes = append(t.Notes, Note{Code: NotePDFBalanceColumnUsedForSign, Text: text, Params: map[string]string{"unsigned_rows": strconv.Itoa(unsigned)}})
	}
}

// parsePDF reads a text-based statement PDF into the same Table the CSV
// path produces: header row first, then one row per transaction.
func parsePDF(data []byte, lim Limits) (*Table, error) {
	lim = lim.withPDFDefaults()
	pages, err := extractPDF(data, lim)
	if err != nil {
		return nil, err
	}
	tbl, err := reconstruct(pages, lim)
	if err != nil {
		return nil, err
	}
	if len(tbl.cols) > lim.MaxColumns {
		return nil, fail("too_many_columns", "Rows may have at most %d columns.", lim.MaxColumns)
	}
	t := &Table{Format: "pdf", ParserVersion: PDFParserVersion, Encoding: "utf-8", HeaderRow: 0}
	t.Notes = append(t.Notes,
		Note{Code: NotePDFTextLayer, Text: "Read from the PDF's text layer (no AI): check every date and amount before confirming."},
		Note{Code: NotePDFTableDetectedByHeader, Text: fmt.Sprintf("The transaction table was recognized by its column headings on page %d: %s.",
			tbl.headerPage, strings.Join(columnNames(tbl.cols), ", ")), Params: map[string]string{"header_page": strconv.Itoa(tbl.headerPage)}})
	deriveSigns(tbl, t)
	if tbl.joined > 0 {
		t.Notes = append(t.Notes, Note{Code: NotePDFRowsJoined, Text: fmt.Sprintf("%d wrapped lines were joined onto the row above with a space; check long descriptions "+
			"(a reference broken over two lines may show a space inside).", tbl.joined),
			Params: map[string]string{"joined_lines": strconv.Itoa(tbl.joined)}})
	}
	header := make([]string, len(tbl.cols))
	for i, c := range tbl.cols {
		header[i] = clip(c.name, lim.MaxCellRunes)
	}
	t.Rows = append(t.Rows, header)
	t.Source = append(t.Source, 1)
	for _, r := range tbl.rows {
		if err := addRow(t, r, len(t.Rows)+1, lim); err != nil {
			return nil, err
		}
	}
	return t, nil
}

func columnNames(cols []column) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.name
	}
	return out
}
