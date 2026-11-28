package render

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/go-text/typesetting/font"
	"github.com/ledongthuc/pdf"
)

// pdfText extracts a PDF's text the way the API tests do (row by row with
// github.com/ledongthuc/pdf, which decodes the fonts' ToUnicode maps).
func pdfText(t *testing.T, data []byte) string {
	t.Helper()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for i := 1; i <= r.NumPage(); i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		rows, err := p.GetTextByRow()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			for _, w := range row.Content {
				b.WriteString(w.S)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// streams returns every stream of the file, inflated when compressed.
func streams(t *testing.T, data []byte) [][]byte {
	t.Helper()
	var out [][]byte
	for _, m := range regexp.MustCompile(`(?s)stream\n(.*?)\nendstream`).FindAllSubmatch(data, -1) {
		zr, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			out = append(out, m[1])
			continue
		}
		b, err := io.ReadAll(zr)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	return out
}

func hindiDoc() Document {
	return Document{Title: "किराया रसीद", Meta: []KV{{"नोट", "दो बार सोचें"}, {"Amount", "₹1,500"}},
		Sections: []Section{{Title: "खर्च (Expenses)", Columns: []Column{{"विवरण", Text}, {"Amount", Money}},
			Rows:  [][]string{{"किराया — मई", "₹1,500"}, {"क्षत्रिय हिंदी पुस्तक", "₹250.00"}, {"Café, naïve résumé", "€12"}},
			Notes: []string{"यह रसीद हाथ से भरें।"}}},
		Watermark: "रवि के लिए, 2026-11-19"}
}

// Hindi, the rupee sign and Latin-1 text are drawn with the embedded Noto
// fonts and extract back exactly, in logical order.
func TestPDFHindiRoundTrip(t *testing.T) {
	var b bytes.Buffer
	if err := PDF(&b, hindiDoc()); err != nil {
		t.Fatal(err)
	}
	txt := pdfText(t, b.Bytes())
	for _, want := range []string{"किराया रसीद", "नोट: दो बार सोचें", "Amount: ₹1,500", "खर्च (Expenses)", "विवरण", "किराया — मई", "₹1,500",
		"क्षत्रिय हिंदी पुस्तक", "₹250.00", "Café, naïve résumé", "€12", "Note: यह रसीद हाथ से भरें।", "रवि के लिए, 2026-11-19",
		"Page 1 - रवि के लिए, 2026-11-19"} {
		if !strings.Contains(txt, want) {
			t.Errorf("PDF text lacks %q:\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "?") {
		t.Errorf("a character was replaced:\n%s", txt)
	}
	raw := b.String()
	for _, want := range []string{"/Subtype /Type0", "/Encoding /Identity-H", "/Subtype /CIDFontType2", "+NotoSans-Regular", "+NotoSans-Bold",
		"+NotoSansDevanagari-Regular", "+NotoSansDevanagari-Bold", "/FontFile2", "/ToUnicode", "/CIDToGIDMap"} {
		if !strings.Contains(raw, want) {
			t.Errorf("PDF lacks %q", want)
		}
	}
	if strings.Contains(raw, "/Type1") || strings.Contains(raw, "WinAnsiEncoding") || strings.Contains(raw, "Helvetica") {
		t.Error("PDF still uses a standard font")
	}
	// The ToUnicode maps hold the Devanagari text (UTF-16BE क = 0915).
	var cmaps string
	for _, s := range streams(t, b.Bytes()) {
		if bytes.Contains(s, []byte("beginbfchar")) {
			cmaps += string(s)
		}
	}
	if !strings.Contains(cmaps, "<0915") || !strings.Contains(cmaps, "<20B9>") {
		t.Errorf("ToUnicode maps lack क or ₹:\n%s", cmaps)
	}
}

// Devanagari is shaped, not drawn glyph by glyph: the short i matra is
// drawn before its consonant, क्ष is one conjunct glyph, and the text of
// each glyph keeps the logical order.
func TestShapingDevanagari(t *testing.T) {
	e, err := newTextEngine()
	if err != nil {
		t.Fatal(err)
	}
	deva := e.maps[0].deva
	gid := func(r rune) uint16 {
		g, ok := deva.NominalGlyph(r)
		if !ok {
			t.Fatalf("no glyph for %q", r)
		}
		return uint16(g)
	}
	ki := e.shape("कि", false)
	if len(ki.glyphs) != 2 || ki.glyphs[1].gid != gid('क') || ki.glyphs[0].gid == gid('क') || ki.glyphs[0].font != fontDeva {
		t.Fatalf("कि = %+v", ki.glyphs)
	}
	if ki.glyphs[0].text+ki.glyphs[1].text != "कि" {
		t.Fatalf("कि text = %q %q", ki.glyphs[0].text, ki.glyphs[1].text)
	}
	ksha := e.shape("क्ष", false)
	if len(ksha.glyphs) != 1 || ksha.glyphs[0].text != "क्ष" || ksha.glyphs[0].gid == gid('क') {
		t.Fatalf("क्ष = %+v", ksha.glyphs)
	}
	mixed := e.shape("₹1,500 किराया Rent", true)
	fonts := map[int]bool{}
	var text strings.Builder
	for _, g := range mixed.glyphs {
		fonts[g.font] = true
		text.WriteString(g.text)
	}
	if !fonts[fontDevaBold] || !fonts[fontSansBold] || fonts[fontSans] || text.String() != "₹1,500 किराया Rent" {
		t.Fatalf("mixed run: fonts %v text %q", fonts, text.String())
	}
}

// Long Hindi text is cut at a cluster boundary with an ellipsis, never
// inside a conjunct, and right-aligned money keeps its column.
func TestPDFFitHindi(t *testing.T) {
	e, err := newTextEngine()
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("क्षत्रिय ", 20)
	st := e.fit(long, 100, bodySize, false)
	if st.widthAt(bodySize) > 100 || !strings.HasSuffix(string(st.runes), "…") {
		t.Fatalf("fit = %q (%.1f pt)", string(st.runes), st.widthAt(bodySize))
	}
	cut := strings.TrimSuffix(string(st.runes), "…")
	if !strings.HasPrefix(long, cut) || strings.HasSuffix(cut, "्") {
		t.Fatalf("cut inside a cluster: %q", cut)
	}
	if got := e.fit("", 100, bodySize, false); len(got.glyphs) != 0 {
		t.Fatal("empty text drew glyphs")
	}
}

// The subset keeps only the drawn outlines: a Latin-only report embeds no
// Devanagari font and stays small.
func TestPDFFontSubset(t *testing.T) {
	var b bytes.Buffer
	if err := PDF(&b, sample()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "NotoSansDevanagari") {
		t.Fatal("a Latin-only report embedded the Devanagari font")
	}
	if b.Len() > 120<<10 {
		t.Fatalf("Latin-only report is %d bytes", b.Len())
	}
	if err := loadFonts(); err != nil {
		t.Fatal(err)
	}
	full := pdfFonts[fontDeva].file
	deva, err := ttTables(full)
	if err != nil {
		t.Fatal(err)
	}
	e, err := newTextEngine()
	if err != nil {
		t.Fatal(err)
	}
	ksha := e.shape("क्ष", false).glyphs[0].gid
	sub, newID, err := subsetTTF(full, map[uint16]bool{ksha: true})
	if err != nil {
		t.Fatal(err)
	}
	st, err := ttTables(sub)
	if err != nil {
		t.Fatal(err)
	}
	if len(st["glyf"]) >= len(deva["glyf"])/10 || st["GSUB"] != nil || st["GPOS"] != nil || st["cmap"] != nil || be16(st["head"][50:]) != 1 {
		t.Fatalf("subset glyf %d of %d bytes, tables %d", len(st["glyf"]), len(deva["glyf"]), len(st))
	}
	n := int(be16(st["maxp"][4:]))
	if n != len(newID) || n < 2 || n > 4 || newID[0] != 0 || int(newID[ksha]) >= n || be16(st["hhea"][34:]) != uint16(n) || len(st["hmtx"]) != 4*n {
		t.Fatalf("subset numbering: %d glyphs, %v", n, newID)
	}
	// The kept glyph keeps its outline and advance.
	if got, want := be16(st["hmtx"][4*int(newID[ksha]):]), uint16(e.maps[0].deva.HorizontalAdvance(font.GID(ksha))); got != want {
		t.Fatalf("advance %d, want %d", got, want)
	}
	if ttChecksum(sub) != 0xB1B0AFBA {
		t.Fatal("subset checksum adjustment is wrong")
	}
}

// Fonts load once and documents render concurrently.
func TestPDFConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var b bytes.Buffer
			if err := PDF(&b, hindiDoc()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}
