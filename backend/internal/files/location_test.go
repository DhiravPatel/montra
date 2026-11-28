package files

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tiff builds a little- or big-endian Exif TIFF block with an IFD0 holding
// the given tags; gps, when not nil, adds a GPS IFD with those tags.
func tiff(bo binary.ByteOrder, ifd0 []uint16, gps []uint16) []byte {
	var b bytes.Buffer
	if bo == binary.LittleEndian {
		b.WriteString("II")
	} else {
		b.WriteString("MM")
	}
	_ = binary.Write(&b, bo, uint16(42))
	_ = binary.Write(&b, bo, uint32(8))
	tags := append([]uint16{}, ifd0...)
	if gps != nil {
		tags = append(tags, tagGPSIFD)
	}
	gpsOffset := uint32(8 + 2 + 12*len(tags) + 4)
	_ = binary.Write(&b, bo, uint16(len(tags)))
	for _, tag := range tags {
		_ = binary.Write(&b, bo, tag)
		_ = binary.Write(&b, bo, uint16(4)) // LONG
		_ = binary.Write(&b, bo, uint32(1))
		if tag == tagGPSIFD {
			_ = binary.Write(&b, bo, gpsOffset)
		} else {
			_ = binary.Write(&b, bo, uint32(1))
		}
	}
	_ = binary.Write(&b, bo, uint32(0)) // no next IFD
	if gps != nil {
		_ = binary.Write(&b, bo, uint16(len(gps)))
		for _, tag := range gps {
			_ = binary.Write(&b, bo, tag)
			_ = binary.Write(&b, bo, uint16(4))
			_ = binary.Write(&b, bo, uint32(1))
			_ = binary.Write(&b, bo, uint32(7))
		}
		_ = binary.Write(&b, bo, uint32(0))
	}
	return b.Bytes()
}

func jpegWith(t *testing.T, app1 ...[]byte) []byte {
	t.Helper()
	var img bytes.Buffer
	if err := jpeg.Encode(&img, image.NewGray(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	raw := img.Bytes()
	var out bytes.Buffer
	out.Write(raw[:2]) // SOI
	for _, seg := range app1 {
		out.Write([]byte{0xFF, 0xE1})
		_ = binary.Write(&out, binary.BigEndian, uint16(len(seg)+2))
		out.Write(seg)
	}
	out.Write(raw[2:])
	return out.Bytes()
}

func pngChunk(typ string, data []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, uint32(len(data)))
	b.WriteString(typ)
	b.Write(data)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(typ), data...)))
	return b.Bytes()
}

// pngWith inserts chunks right after IHDR.
func pngWith(t *testing.T, chunks ...[]byte) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	ihdrEnd := 8 + 12 + 13
	out := append([]byte{}, raw[:ihdrEnd]...)
	for _, c := range chunks {
		out = append(out, c...)
	}
	return append(out, raw[ihdrEnd:]...)
}

func webpWith(chunks ...[]byte) []byte {
	var body bytes.Buffer
	body.WriteString("WEBP")
	// A minimal VP8L chunk header is enough for the metadata walk.
	vp8l := []byte{0x2f, 0x00, 0x00, 0x00, 0x00}
	body.WriteString("VP8L")
	_ = binary.Write(&body, binary.LittleEndian, uint32(len(vp8l)))
	body.Write(vp8l)
	body.WriteByte(0) // padding to an even size
	for _, c := range chunks {
		body.Write(c)
	}
	var out bytes.Buffer
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}

func webpChunk(typ string, data []byte) []byte {
	var b bytes.Buffer
	b.WriteString(typ)
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(data)))
	b.Write(data)
	if len(data)%2 == 1 {
		b.WriteByte(0)
	}
	return b.Bytes()
}

func check(t *testing.T, name string, k Kind, data []byte, want bool) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "img")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := HasLocation(path, k); got != want {
		t.Errorf("%s: HasLocation = %v, want %v", name, got, want)
	}
}

func TestHasLocation(t *testing.T) {
	exif := func(b []byte) []byte { return append([]byte("Exif\x00\x00"), b...) }
	orientationOnly := tiff(binary.BigEndian, []uint16{0x0112}, nil)
	withGPS := tiff(binary.LittleEndian, []uint16{0x0112}, []uint16{0x0000, tagGPSLatitude, 0x0003, tagGPSLongitude})
	gpsVersionOnly := tiff(binary.BigEndian, nil, []uint16{0x0000})
	xmp := append([]byte("http://ns.adobe.com/xap/1.0/\x00"), []byte(`<x:xmpmeta><rdf:Description exif:GPSLatitude="51,30N"/></x:xmpmeta>`)...)

	// JPEG: no metadata, orientation only (what the clients keep), GPS
	// coordinates, a GPS block without coordinates, XMP GPS, damaged Exif.
	check(t, "jpeg plain", KindJPEG, jpegWith(t), false)
	check(t, "jpeg orientation", KindJPEG, jpegWith(t, exif(orientationOnly)), false)
	check(t, "jpeg gps", KindJPEG, jpegWith(t, exif(withGPS)), true)
	check(t, "jpeg gps version only", KindJPEG, jpegWith(t, exif(gpsVersionOnly)), false)
	check(t, "jpeg xmp gps", KindJPEG, jpegWith(t, xmp), true)
	check(t, "jpeg damaged exif", KindJPEG, jpegWith(t, exif([]byte("II*\x00\xff\xff\xff\x7f"))), true)

	// PNG: eXIf, XMP in iTXt, ImageMagick's compressed raw Exif profile.
	check(t, "png plain", KindPNG, pngWith(t), false)
	check(t, "png exif orientation", KindPNG, pngWith(t, pngChunk("eXIf", orientationOnly)), false)
	check(t, "png exif gps", KindPNG, pngWith(t, pngChunk("eXIf", withGPS)), true)
	check(t, "png text comment", KindPNG, pngWith(t, pngChunk("tEXt", []byte("Comment\x00hello"))), false)
	itxt := append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), []byte(`<exif:GPSLongitude>0,7W</exif:GPSLongitude>`)...)
	check(t, "png xmp gps", KindPNG, pngWith(t, pngChunk("iTXt", itxt)), true)
	profile := "\nexif\n" + strings.Repeat(" ", 6) + "100\n" + hex.EncodeToString(exif(withGPS)) + "\n"
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	_, _ = zw.Write([]byte(profile))
	_ = zw.Close()
	check(t, "png raw profile gps", KindPNG, pngWith(t, pngChunk("zTXt", append([]byte("Raw profile type exif\x00\x00"), z.Bytes()...))), true)

	// WebP: EXIF and XMP chunks.
	check(t, "webp plain", KindWEBP, webpWith(), false)
	check(t, "webp exif orientation", KindWEBP, webpWith(webpChunk("EXIF", orientationOnly)), false)
	check(t, "webp exif gps", KindWEBP, webpWith(webpChunk("EXIF", withGPS)), true)
	check(t, "webp xmp gps", KindWEBP, webpWith(webpChunk("XMP ", xmp[29:])), true)

	// Other kinds are not inspected.
	check(t, "pdf", KindPDF, []byte("%PDF-1.4 GPSLatitude"), false)
}
