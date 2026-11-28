package render

import (
	"bytes"
	"strings"
	"testing"
)

// Section widths are relative PDF column widths: a wider column keeps
// text the equal split would cut off.
func TestPDFSectionWidths(t *testing.T) {
	long := strings.Repeat("x", 60) + "END"
	draw := func(widths []float64) string {
		var b bytes.Buffer
		doc := Document{Title: "W", Sections: []Section{{Title: "S", Columns: []Column{{Title: "A", Kind: Text}, {Title: "B", Kind: Text}},
			Rows: [][]string{{"a", long}}, Widths: widths}}}
		if err := PDF(&b, doc); err != nil {
			t.Fatal(err)
		}
		return pdfText(t, b.Bytes())
	}
	if strings.Contains(draw(nil), "END") {
		t.Fatal("an equal split should cut the long cell")
	}
	if !strings.Contains(draw([]float64{1, 4}), "END") {
		t.Fatal("the wide column cut the cell")
	}
}
