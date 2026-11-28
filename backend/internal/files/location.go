package files

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/hex"
	"io"
	"net/http"
	"os"

	"montra/backend/internal/platform/apperr"
)

// Location metadata (STOR-010). Images that other people can see must not
// say where they were taken. The clients remove metadata before uploading
// (web shared/files, mobile ImagePreparer); the server does not trust that
// and refuses, rather than rewrites, an image that still carries a
// location: uploads are stored byte for byte as checksummed by the client,
// so the pipeline validates and rejects but never edits content.

// locationReason is stored as the file's rejection_reason.
const locationReason = "the photo contains location data"

// CodeLocationMetadata is details[0].code of the 422 UNSUPPORTED_MEDIA_TYPE
// answered for an image that records where it was taken.
const CodeLocationMetadata = "location_metadata"

func errLocation() error {
	msg := "The photo contains location data. Remove it (or let the app prepare the photo) and try again."
	return apperr.New(apperr.CodeUnsupportedMedia, http.StatusUnprocessableEntity, msg).
		WithDetails(apperr.Detail{Field: "body", Code: CodeLocationMetadata, Message: msg})
}

// maxMetadataBytes bounds how much metadata is read or inflated.
const maxMetadataBytes = 4 << 20

// HasLocation reports whether a sniffed JPEG, PNG or WebP image carries a
// location: an Exif GPS block with a latitude or longitude, or XMP GPS
// properties. Metadata that cannot be parsed is treated as carrying one
// (refusing is the safe answer); other kinds return false.
func HasLocation(path string, k Kind) bool {
	f, err := os.Open(path) //nolint:gosec // server-created temp file
	if err != nil {
		return true
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, 64<<20))
	if err != nil {
		return true
	}
	switch k {
	case KindJPEG:
		return jpegHasLocation(data)
	case KindPNG:
		return pngHasLocation(data)
	case KindWEBP:
		return webpHasLocation(data)
	}
	return false
}

var (
	exifHeader = []byte("Exif\x00\x00")
	xmpHeader  = []byte("http://ns.adobe.com/xap/1.0/\x00")
)

// xmpHasLocation looks for the XMP Exif GPS properties (exif:GPSLatitude,
// exif:GPSLongitude, in element or attribute form).
func xmpHasLocation(b []byte) bool {
	return bytes.Contains(b, []byte("GPSLatitude")) || bytes.Contains(b, []byte("GPSLongitude"))
}

// jpegHasLocation walks the marker segments up to the image data.
func jpegHasLocation(b []byte) bool {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return false
	}
	i := 2
	for i+4 <= len(b) {
		if b[i] != 0xFF {
			return false // not a marker: the sniffed decoder accepted it, nothing more to read
		}
		marker := b[i+1]
		switch {
		case marker == 0xFF: // fill byte
			i++
			continue
		case marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7):
			i += 2
			continue
		case marker == 0xDA || marker == 0xD9: // start of scan / end of image: no metadata after this
			return false
		}
		n := int(binary.BigEndian.Uint16(b[i+2 : i+4]))
		if n < 2 || i+2+n > len(b) {
			return true // truncated metadata segment
		}
		seg := b[i+4 : i+2+n]
		if marker == 0xE1 {
			switch {
			case bytes.HasPrefix(seg, exifHeader):
				if tiffHasLocation(seg[len(exifHeader):]) {
					return true
				}
			case bytes.HasPrefix(seg, xmpHeader):
				if xmpHasLocation(seg) {
					return true
				}
			}
		}
		i += 2 + n
	}
	return false
}

// pngHasLocation checks the eXIf chunk and the text chunks that carry XMP
// or raw Exif profiles (tEXt, zTXt, iTXt; compressed text is inflated with
// a size limit).
func pngHasLocation(b []byte) bool {
	const sigLen = 8
	i := sigLen
	for i+12 <= len(b) {
		n := int(binary.BigEndian.Uint32(b[i : i+4]))
		typ := string(b[i+4 : i+8])
		if n < 0 || n > len(b)-i-12 {
			return true
		}
		data := b[i+8 : i+8+n]
		switch typ {
		case "eXIf":
			if tiffHasLocation(data) {
				return true
			}
		case "tEXt", "zTXt", "iTXt":
			if text, ok := pngText(typ, data); !ok || textHasLocation(text) {
				return true
			}
		case "IEND":
			return false
		}
		i += 12 + n
	}
	return false
}

// pngText returns a text chunk's keyword and text (inflated when
// compressed). ok is false when the chunk cannot be read.
func pngText(typ string, data []byte) (pngTextChunk, bool) {
	k := bytes.IndexByte(data, 0)
	if k < 0 {
		return pngTextChunk{}, false
	}
	out := pngTextChunk{keyword: string(data[:k])}
	rest := data[k+1:]
	switch typ {
	case "tEXt":
		out.text = rest
	case "zTXt":
		if len(rest) < 1 {
			return out, false
		}
		t, ok := inflate(rest[1:])
		if !ok {
			return out, false
		}
		out.text = t
	case "iTXt":
		if len(rest) < 2 {
			return out, false
		}
		compressed := rest[0] == 1
		rest = rest[2:]
		// Language tag and translated keyword, each NUL-terminated.
		for range 2 {
			j := bytes.IndexByte(rest, 0)
			if j < 0 {
				return out, false
			}
			rest = rest[j+1:]
		}
		if compressed {
			t, ok := inflate(rest)
			if !ok {
				return out, false
			}
			rest = t
		}
		out.text = rest
	}
	return out, true
}

type pngTextChunk struct {
	keyword string
	text    []byte
}

// textHasLocation recognizes XMP packets and the "Raw profile type exif"
// (or APP1) text chunks ImageMagick and others write: hex-encoded Exif.
func textHasLocation(c pngTextChunk) bool {
	switch c.keyword {
	case "XML:com.adobe.xmp":
		return xmpHasLocation(c.text)
	case "Raw profile type exif", "Raw profile type APP1":
		raw, ok := rawProfile(c.text)
		if !ok {
			return true
		}
		raw = bytes.TrimPrefix(raw, exifHeader)
		return tiffHasLocation(raw)
	}
	return xmpHasLocation(c.text)
}

// rawProfile decodes "\nexif\n   <length>\n<hex lines>".
func rawProfile(t []byte) ([]byte, bool) {
	lines := 0
	i := 0
	for i < len(t) && lines < 3 {
		if t[i] == '\n' {
			lines++
		}
		i++
	}
	if lines < 3 {
		return nil, false
	}
	digits := make([]byte, 0, len(t)-i)
	for _, c := range t[i:] {
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') {
			digits = append(digits, c)
		}
	}
	if len(digits)%2 != 0 {
		return nil, false
	}
	out := make([]byte, len(digits)/2)
	if _, err := hex.Decode(out, digits); err != nil {
		return nil, false
	}
	return out, true
}

func inflate(b []byte) ([]byte, bool) {
	r, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, false
	}
	defer func() { _ = r.Close() }()
	out, err := io.ReadAll(io.LimitReader(r, maxMetadataBytes+1))
	if err != nil || len(out) > maxMetadataBytes {
		return nil, false
	}
	return out, true
}

// webpHasLocation checks the EXIF and XMP chunks of a RIFF WebP file.
func webpHasLocation(b []byte) bool {
	if len(b) < 12 {
		return false
	}
	i := 12
	for i+8 <= len(b) {
		typ := string(b[i : i+4])
		n := int(binary.LittleEndian.Uint32(b[i+4 : i+8]))
		if n < 0 || n > len(b)-i-8 {
			return true
		}
		data := b[i+8 : i+8+n]
		switch typ {
		case "EXIF":
			if tiffHasLocation(bytes.TrimPrefix(data, exifHeader)) {
				return true
			}
		case "XMP ":
			if xmpHasLocation(data) {
				return true
			}
		}
		i += 8 + n + n%2 // chunks are padded to an even size
	}
	return false
}

// Exif tags.
const (
	tagGPSIFD       = 0x8825
	tagGPSLatitude  = 0x0002
	tagGPSLongitude = 0x0004
)

// tiffHasLocation parses an Exif TIFF structure: IFD0's GPS pointer and,
// when present, whether the GPS IFD records a latitude or longitude. A
// GPS block without coordinates (only a version, say) is not a location.
func tiffHasLocation(t []byte) bool {
	if len(t) < 8 {
		return len(t) > 0
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return true
	}
	if bo.Uint16(t[2:4]) != 42 {
		return true
	}
	gps, found, ok := ifdTag(t, bo, bo.Uint32(t[4:8]), tagGPSIFD)
	if !ok {
		return true
	}
	if !found {
		return false
	}
	for _, tag := range []uint16{tagGPSLatitude, tagGPSLongitude} {
		_, found, ok := ifdTag(t, bo, gps, tag)
		if !ok || found {
			return true
		}
	}
	return false
}

// ifdTag finds tag in the IFD at offset and returns its 4-byte value field
// (for a pointer tag, the offset it points to). ok is false when the IFD is
// out of bounds.
func ifdTag(t []byte, bo binary.ByteOrder, offset uint32, tag uint16) (value uint32, found, ok bool) {
	off := int64(offset)
	if off < 8 || off+2 > int64(len(t)) {
		return 0, false, false
	}
	count := int64(bo.Uint16(t[off : off+2]))
	if off+2+count*12 > int64(len(t)) {
		return 0, false, false
	}
	for e := range count {
		at := off + 2 + e*12
		if bo.Uint16(t[at:at+2]) == tag {
			return bo.Uint32(t[at+8 : at+12]), true, true
		}
	}
	return 0, false, true
}
