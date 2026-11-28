package render

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"strings"
	"unicode/utf16"
)

// objsPerFont is how many PDF objects one embedded font takes: Type0
// font, CIDFontType2, font descriptor, FontFile2, ToUnicode CMap and
// CIDToGIDMap, in that order.
const objsPerFont = 6

// usedFonts lists the fonts the document drew with, in slot order.
func (e *textEngine) usedFonts() []int {
	var out []int
	for i, u := range e.used {
		if u != nil {
			out = append(out, i)
		}
	}
	return out
}

// fontResources is the /Font resource dictionary for fonts numbered from
// base (objsPerFont objects each, in usedFonts order).
func (e *textEngine) fontResources(base int) string {
	var b strings.Builder
	b.WriteString("<<")
	for k, f := range e.usedFonts() {
		fmt.Fprintf(&b, " /F%d %d 0 R", f+1, base+objsPerFont*k)
	}
	b.WriteString(" >>")
	return b.String()
}

// writeFonts writes every used font's objects; obj writes a plain object
// and flate a compressed stream object (extra entries go in its dict).
func (e *textEngine) writeFonts(base int, obj func(string), flate func(dict string, data []byte) error) error {
	for k, fi := range e.usedFonts() {
		n := base + objsPerFont*k
		f, u := pdfFonts[fi], e.used[fi]
		gids := map[uint16]bool{}
		for _, key := range u.keys {
			gids[key.gid] = true
		}
		sub, newID, err := subsetTTF(f.file, gids)
		if err != nil {
			return fmt.Errorf("render: subset %s: %w", f.name, err)
		}
		name := subsetTag(u) + "+" + f.name
		obj(fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>",
			name, n+1, n+4))
		var w strings.Builder
		w.WriteString("[1 [")
		for i, key := range u.keys {
			if i > 0 {
				w.WriteByte(' ')
			}
			fmt.Fprintf(&w, "%d", key.width)
		}
		w.WriteString("]]")
		obj(fmt.Sprintf("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> "+
			"/FontDescriptor %d 0 R /DW 0 /W %s /CIDToGIDMap %d 0 R >>", name, n+2, w.String(), n+5))
		obj(fmt.Sprintf("<< /Type /FontDescriptor /FontName /%s /Flags 4 /FontBBox [%d %d %d %d] /ItalicAngle 0 /Ascent %d /Descent %d "+
			"/CapHeight %d /StemV %d /FontFile2 %d 0 R >>", name, f.bbox[0], f.bbox[1], f.bbox[2], f.bbox[3], f.ascent, f.descent, f.capHeight, f.stemV, n+3))
		if err := flate(fmt.Sprintf("/Length1 %d", len(sub)), sub); err != nil {
			return err
		}
		if err := flate("", toUnicode(u)); err != nil {
			return err
		}
		m := make([]byte, 2*(len(u.keys)+1))
		for i, key := range u.keys {
			binary.BigEndian.PutUint16(m[2*(i+1):], newID[key.gid])
		}
		if err := flate("", m); err != nil {
			return err
		}
	}
	return nil
}

// subsetTag is the six-letter prefix PDF requires on a subset font's name,
// derived from the glyphs it holds.
func subsetTag(u *fontUse) string {
	h := fnv.New32a()
	for _, k := range u.keys {
		_, _ = h.Write([]byte{byte(k.gid >> 8), byte(k.gid)})
	}
	v := h.Sum32()
	tag := make([]byte, 6)
	for i := range tag {
		tag[i] = byte('A' + v%26)
		v /= 26
	}
	return string(tag)
}

// toUnicode is the CMap that maps each CID back to its text.
func toUnicode(u *fontUse) []byte {
	var b strings.Builder
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n" +
		"/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n" +
		"1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	for start := 0; start < len(u.keys); start += 100 {
		end := min(start+100, len(u.keys))
		fmt.Fprintf(&b, "%d beginbfchar\n", end-start)
		for i := start; i < end; i++ {
			fmt.Fprintf(&b, "<%04X> <", i+1)
			for _, c := range utf16.Encode([]rune(u.keys[i].text)) {
				fmt.Fprintf(&b, "%04X", c)
			}
			b.WriteString(">\n")
		}
		b.WriteString("endbfchar\n")
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return []byte(b.String())
}
