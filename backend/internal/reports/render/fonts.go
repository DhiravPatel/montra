package render

import (
	"bytes"
	"embed"
	"fmt"
	"sync"

	"github.com/go-text/typesetting/font"
)

// The PDF fonts are Noto Sans (Latin, Greek, Cyrillic, ₹) and Noto Sans
// Devanagari (Hindi, Marathi and ₹), regular and bold, under the SIL Open
// Font License 1.1 (fonts/README.md names the release and checksums). They
// are compiled in, so nothing is fetched at run time, and every PDF embeds
// only the glyphs it draws (subset.go).
//
//go:embed fonts/NotoSans-Regular.ttf fonts/NotoSans-Bold.ttf fonts/NotoSansDevanagari-Regular.ttf fonts/NotoSansDevanagari-Bold.ttf
var fontFS embed.FS

// Font slots: index into pdfFonts, also the resource name F1..F4.
const (
	fontSans = iota
	fontSansBold
	fontDeva
	fontDevaBold
	numFonts
)

// pdfFont is one embedded font: its PostScript name, the file and the
// parsed tables (a *font.Font is safe for concurrent use; faces are not).
type pdfFont struct {
	name string
	file []byte
	font *font.Font
	// metrics in 1/1000 em for the font descriptor
	ascent, descent, capHeight int
	bbox                       [4]int
	stemV                      int
}

var (
	fontsOnce sync.Once
	fontsErr  error
	pdfFonts  [numFonts]*pdfFont
)

// loadFonts parses the embedded fonts once.
func loadFonts() error {
	fontsOnce.Do(func() {
		for i, f := range []struct{ path, name string }{
			{"fonts/NotoSans-Regular.ttf", "NotoSans-Regular"},
			{"fonts/NotoSans-Bold.ttf", "NotoSans-Bold"},
			{"fonts/NotoSansDevanagari-Regular.ttf", "NotoSansDevanagari-Regular"},
			{"fonts/NotoSansDevanagari-Bold.ttf", "NotoSansDevanagari-Bold"},
		} {
			data, err := fontFS.ReadFile(f.path)
			if err != nil {
				fontsErr = err
				return
			}
			face, err := font.ParseTTF(bytes.NewReader(data))
			if err != nil {
				fontsErr = fmt.Errorf("render: parse %s: %w", f.path, err)
				return
			}
			pf := &pdfFont{name: f.name, file: data, font: face.Font, stemV: 80}
			if i == fontSansBold || i == fontDevaBold {
				pf.stemV = 140
			}
			if err := pf.readMetrics(); err != nil {
				fontsErr = fmt.Errorf("render: %s: %w", f.path, err)
				return
			}
			pdfFonts[i] = pf
		}
	})
	return fontsErr
}

// readMetrics reads the font descriptor values from the head, hhea and
// OS/2 tables, scaled to 1/1000 em.
func (f *pdfFont) readMetrics() error {
	tables, err := ttTables(f.file)
	if err != nil {
		return err
	}
	head, hhea := tables["head"], tables["hhea"]
	if len(head) < 54 || len(hhea) < 36 {
		return fmt.Errorf("short head or hhea table")
	}
	upem := int(be16(head[18:]))
	if upem == 0 {
		return fmt.Errorf("unitsPerEm is 0")
	}
	scale := func(v int16) int { return int(v) * 1000 / upem }
	f.bbox = [4]int{scale(int16(be16(head[36:]))), scale(int16(be16(head[38:]))), scale(int16(be16(head[40:]))), scale(int16(be16(head[42:])))}
	f.ascent, f.descent = scale(int16(be16(hhea[4:]))), scale(int16(be16(hhea[6:])))
	f.capHeight = f.ascent
	if os2 := tables["OS/2"]; len(os2) >= 90 && be16(os2) >= 2 {
		f.capHeight = scale(int16(be16(os2[88:])))
	}
	return nil
}
