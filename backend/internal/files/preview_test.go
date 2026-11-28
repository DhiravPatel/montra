package files

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// orientationTIFF builds an Exif TIFF block whose IFD0 holds only the
// orientation tag (a SHORT), in the given byte order.
func orientationTIFF(bo binary.ByteOrder, orientation uint16) []byte {
	var b bytes.Buffer
	if bo == binary.LittleEndian {
		b.WriteString("II")
	} else {
		b.WriteString("MM")
	}
	_ = binary.Write(&b, bo, uint16(42))
	_ = binary.Write(&b, bo, uint32(8))
	_ = binary.Write(&b, bo, uint16(1))
	_ = binary.Write(&b, bo, uint16(tagOrientation))
	_ = binary.Write(&b, bo, uint16(3)) // SHORT
	_ = binary.Write(&b, bo, uint32(1))
	_ = binary.Write(&b, bo, orientation)
	_ = binary.Write(&b, bo, uint16(0)) // padding of the 4-byte value field
	_ = binary.Write(&b, bo, uint32(0)) // next IFD
	return b.Bytes()
}

func pixelAt(t *testing.T, v VariantInfo, x, y int) color.RGBA {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(v.Data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, a := img.At(x, y).RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

func variant(t *testing.T, vs []VariantInfo, name string) VariantInfo {
	t.Helper()
	for _, v := range vs {
		if v.Variant == name {
			return v
		}
	}
	t.Fatalf("no %s variant in %v", name, vs)
	return VariantInfo{}
}

// A 4×2 PNG with an eXIf orientation 6 (rotate 90° clockwise) comes out
// 2×4 with the pixels moved accordingly; the output carries no metadata.
func TestRenderVariantsAppliesOrientation(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		for x := range 4 {
			src.Set(x, y, color.NRGBA{R: uint8(x * 60), G: uint8(y * 200), B: 10, A: 255})
		}
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, src); err != nil {
		t.Fatal(err)
	}
	b := raw.Bytes()
	ihdrEnd := 8 + 12 + 13
	withExif := append(append(append([]byte{}, b[:ihdrEnd]...), pngChunk("eXIf", orientationTIFF(binary.BigEndian, 6))...), b[ihdrEnd:]...)
	if got := Orientation(withExif); got != 6 {
		t.Fatalf("Orientation = %d, want 6", got)
	}
	vs, err := RenderVariants(withExif)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if v.Width != 2 || v.Height != 4 {
			t.Fatalf("%s is %dx%d, want 2x4 after rotation", v.Variant, v.Width, v.Height)
		}
		if v.ContentType != "image/jpeg" {
			t.Fatalf("%s content type %s, want JPEG for an opaque source", v.Variant, v.ContentType)
		}
		if bytes.Contains(v.Data, []byte("eXIf")) || bytes.Contains(v.Data, []byte("Exif")) {
			t.Fatalf("%s still carries Exif", v.Variant)
		}
	}
	// Source (0,0) (dark) lands at (h-1-0, 0) = (1,0); source (3,1) (bright red, green) at (0,3).
	thumb := variant(t, vs, VariantThumb)
	if p := pixelAt(t, thumb, 1, 0); p.R > 40 || p.G > 40 {
		t.Fatalf("pixel (1,0) = %v, want the dark top-left source pixel", p)
	}
	if p := pixelAt(t, thumb, 0, 3); p.R < 120 || p.G < 120 {
		t.Fatalf("pixel (0,3) = %v, want the bright bottom-right source pixel", p)
	}
	// Without an orientation the geometry is untouched.
	plain, err := RenderVariants(b)
	if err != nil {
		t.Fatal(err)
	}
	if v := variant(t, plain, VariantPreview); v.Width != 4 || v.Height != 2 {
		t.Fatalf("unoriented preview %dx%d", v.Width, v.Height)
	}
}

// JPEG APP1 orientation is read in both byte orders; metadata is gone
// from the output.
func TestOrientationFromJPEGAndWebP(t *testing.T) {
	for _, bo := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		b := jpegWith(t, append(append([]byte{}, exifHeader...), orientationTIFF(bo, 8)...))
		if got := Orientation(b); got != 8 {
			t.Fatalf("%v JPEG orientation = %d, want 8", bo, got)
		}
		vs, err := RenderVariants(b)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(variant(t, vs, VariantThumb).Data, exifHeader) {
			t.Fatal("thumb keeps the Exif segment")
		}
	}
	if got := Orientation(jpegWith(t)); got != 1 {
		t.Fatalf("plain JPEG orientation = %d", got)
	}
	if got := Orientation(webpWith(webpChunk("EXIF", append(append([]byte{}, exifHeader...), orientationTIFF(binary.LittleEndian, 3)...)))); got != 3 {
		t.Fatalf("WebP orientation = %d, want 3", got)
	}
	// An out-of-range or wrongly typed orientation is ignored.
	if got := Orientation(jpegWith(t, append(append([]byte{}, exifHeader...), orientationTIFF(binary.BigEndian, 9)...))); got != 1 {
		t.Fatalf("orientation 9 accepted: %d", got)
	}
}

// Transparent sources stay PNG (JPEG would flatten them); opaque PNGs
// become JPEG.
func TestRenderVariantsKeepsAlphaAsPNG(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	src.Set(2, 2, color.NRGBA{R: 255, A: 255})
	var raw bytes.Buffer
	if err := png.Encode(&raw, src); err != nil {
		t.Fatal(err)
	}
	vs, err := RenderVariants(raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if v.ContentType != "image/png" {
			t.Fatalf("%s content type %s, want PNG for a transparent source", v.Variant, v.ContentType)
		}
	}
	if p := pixelAt(t, variant(t, vs, VariantThumb), 0, 0); p.A != 0 {
		t.Fatalf("transparency lost: %v", p)
	}
	opaque := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for y := range 10 {
		for x := range 10 {
			opaque.Set(x, y, color.RGBA{B: 200, A: 255})
		}
	}
	raw.Reset()
	if err := png.Encode(&raw, opaque); err != nil {
		t.Fatal(err)
	}
	vs, err = RenderVariants(raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if ct := variant(t, vs, VariantPreview).ContentType; ct != "image/jpeg" {
		t.Fatalf("opaque PNG rendered as %s", ct)
	}
}

// Large images are scaled to the longest edge (never up) and the thumb is
// derived from the preview.
func TestRenderVariantsScalesDown(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 3000, 1000))
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, src, &jpeg.Options{Quality: 50}); err != nil {
		t.Fatal(err)
	}
	vs, err := RenderVariants(raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if v := variant(t, vs, VariantPreview); v.Width != 1024 || v.Height != 341 {
		t.Fatalf("preview %dx%d, want 1024x341", v.Width, v.Height)
	}
	if v := variant(t, vs, VariantThumb); v.Width != 256 || v.Height != 85 {
		t.Fatalf("thumb %dx%d, want 256x85", v.Width, v.Height)
	}
	small := image.NewGray(image.Rect(0, 0, 100, 40))
	raw.Reset()
	if err := jpeg.Encode(&raw, small, nil); err != nil {
		t.Fatal(err)
	}
	vs, err = RenderVariants(raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if v.Width != 100 || v.Height != 40 {
			t.Fatalf("%s upscaled to %dx%d", v.Variant, v.Width, v.Height)
		}
	}
}

// A header claiming more pixels than the limits is refused before any
// pixel is decoded (decompression bomb guard).
func TestRenderVariantsRefusesBombs(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], 20_000)
	binary.BigEndian.PutUint32(ihdr[4:8], 20_000)
	copy(ihdr[8:], raw[8+8+8:8+8+13]) // bit depth, colour type, compression, filter, interlace
	bomb := append(append([]byte{}, raw[:8]...), pngChunk("IHDR", ihdr)...)
	bomb = append(bomb, raw[8+12+13:]...)
	_, err := RenderVariants(bomb)
	if !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("bomb error = %v, want ErrImageTooLarge", err)
	}
	if _, err := RenderVariants([]byte("not an image")); err == nil {
		t.Fatal("garbage decoded")
	}
}

// Every orientation maps a 3×2 image to the expected size.
func TestOrientMapsEveryCase(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	for o := 1; o <= 8; o++ {
		out := orient(img, o)
		w, h := out.Bounds().Dx(), out.Bounds().Dy()
		if o >= 5 && (w != 2 || h != 3) || o < 5 && (w != 3 || h != 2) {
			t.Fatalf("orientation %d: %dx%d", o, w, h)
		}
	}
	// Orientation 2 mirrors horizontally: the red pixel moves to the right edge.
	if r, _, _, _ := orient(img, 2).At(2, 0).RGBA(); r>>8 != 255 {
		t.Fatal("mirror did not move the pixel")
	}
}
