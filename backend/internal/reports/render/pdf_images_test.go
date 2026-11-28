package render

import (
	"bytes"
	"image"
	"image/jpeg"
	"strings"
	"testing"
)

// Images become their own pages and attachments are embedded files; a
// document without them is unchanged.
func TestPDFImagesAndAttachments(t *testing.T) {
	var img bytes.Buffer
	if err := jpeg.Encode(&img, image.NewRGBA(image.Rect(0, 0, 8, 4)), nil); err != nil {
		t.Fatal(err)
	}
	d := Document{Title: "Claim pack", Images: []Image{{Caption: "Photo", JPEG: img.Bytes(), Width: 8, Height: 4}},
		Attachments: []Attachment{{Name: "invoice.pdf", MIME: "application/pdf", Data: []byte("%PDF-1.4 x")}}}
	var out bytes.Buffer
	if err := PDF(&out, d); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{"/Count 2", "/Subtype /Image", "/DCTDecode", "/Im", "/EmbeddedFiles", "(001 invoice.pdf)", "/Subtype /application#2Fpdf",
		"/PageMode /UseAttachments"} {
		if !strings.Contains(s, want) {
			t.Fatalf("PDF misses %q", want)
		}
	}
	var plain bytes.Buffer
	if err := PDF(&plain, Document{Title: "Plain"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain.String(), "/EmbeddedFiles") || strings.Contains(plain.String(), "/XObject") || !strings.Contains(plain.String(), "/Count 1") {
		t.Fatal("a plain document changed")
	}
}
