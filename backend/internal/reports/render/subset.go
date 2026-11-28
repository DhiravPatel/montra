package render

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
)

// A TrueType subset for embedding: only the glyphs a document draws (plus
// .notdef and the components of composite glyphs) are kept, renumbered
// from 0 in their original order; the PDF's CIDToGIDMap points at the new
// numbers. The cmap and the layout tables (GSUB, GPOS, GDEF) are dropped:
// a CIDFontType2 font is addressed by glyph number, and the text is
// already shaped.

func be16(b []byte) uint16 { return binary.BigEndian.Uint16(b) }
func be32(b []byte) uint32 { return binary.BigEndian.Uint32(b) }

// ttTables returns the tables of a TrueType font by tag.
func ttTables(data []byte) (map[string][]byte, error) {
	if len(data) < 12 {
		return nil, errors.New("font too short")
	}
	n := int(be16(data[4:]))
	if len(data) < 12+16*n {
		return nil, errors.New("font table directory truncated")
	}
	out := make(map[string][]byte, n)
	for i := 0; i < n; i++ {
		rec := data[12+16*i:]
		off, length := int(be32(rec[8:])), int(be32(rec[12:]))
		if off < 0 || length < 0 || off+length > len(data) {
			return nil, fmt.Errorf("font table %q out of range", rec[:4])
		}
		out[string(rec[:4])] = data[off : off+length]
	}
	return out, nil
}

// subsetTables are the tables a subset copies as they are.
var subsetTables = []string{"OS/2", "cvt ", "fpgm", "name", "prep"}

// subsetTTF returns a font holding only the glyphs in used (plus .notdef
// and composite components) and the old-to-new glyph number map.
func subsetTTF(data []byte, used map[uint16]bool) ([]byte, map[uint16]uint16, error) {
	tables, err := ttTables(data)
	if err != nil {
		return nil, nil, err
	}
	head, hhea, maxp, hmtx, loca, glyf := tables["head"], tables["hhea"], tables["maxp"], tables["hmtx"], tables["loca"], tables["glyf"]
	if len(head) < 54 || len(hhea) < 36 || len(maxp) < 6 || glyf == nil || loca == nil {
		return nil, nil, errors.New("not a TrueType (glyf) font")
	}
	numGlyphs := int(be16(maxp[4:]))
	nhm := int(be16(hhea[34:]))
	if nhm < 1 || nhm > numGlyphs || len(hmtx) < 4*nhm+2*(numGlyphs-nhm) {
		return nil, nil, errors.New("hmtx table truncated")
	}
	long := be16(head[50:]) == 1
	offsets := make([]int, numGlyphs+1)
	for i := range offsets {
		switch {
		case long && len(loca) >= 4*(i+1):
			offsets[i] = int(be32(loca[4*i:]))
		case !long && len(loca) >= 2*(i+1):
			offsets[i] = 2 * int(be16(loca[2*i:]))
		default:
			return nil, nil, errors.New("loca table truncated")
		}
	}
	glyph := func(g int) []byte {
		if g < 0 || g >= numGlyphs || offsets[g] > offsets[g+1] || offsets[g+1] > len(glyf) {
			return nil
		}
		return glyf[offsets[g]:offsets[g+1]]
	}
	// components calls fn with the offset of each component's glyph
	// number in a composite glyph.
	components := func(b []byte, fn func(at int)) {
		if len(b) < 10 || int16(be16(b)) >= 0 {
			return
		}
		for p := 10; p+4 <= len(b); {
			flags := be16(b[p:])
			fn(p + 2)
			p += 4
			if flags&0x0001 != 0 { // ARG_1_AND_2_ARE_WORDS
				p += 4
			} else {
				p += 2
			}
			switch {
			case flags&0x0008 != 0: // WE_HAVE_A_SCALE
				p += 2
			case flags&0x0040 != 0: // WE_HAVE_AN_X_AND_Y_SCALE
				p += 4
			case flags&0x0080 != 0: // WE_HAVE_A_TWO_BY_TWO
				p += 8
			}
			if flags&0x0020 == 0 { // MORE_COMPONENTS
				return
			}
		}
	}

	keep := make([]bool, numGlyphs)
	var stack []int
	add := func(g int) {
		if g >= 0 && g < numGlyphs && !keep[g] {
			keep[g] = true
			stack = append(stack, g)
		}
	}
	add(0)
	for g := range used {
		add(int(g))
	}
	for len(stack) > 0 {
		b := glyph(stack[len(stack)-1])
		stack = stack[:len(stack)-1]
		components(b, func(at int) { add(int(be16(b[at:]))) })
	}
	newID := map[uint16]uint16{}
	var order []int
	for g, k := range keep {
		if k {
			newID[uint16(g)] = uint16(len(order))
			order = append(order, g)
		}
	}

	var newGlyf []byte
	newLoca := make([]byte, 4*(len(order)+1))
	newHmtx := make([]byte, 4*len(order))
	for i, g := range order {
		binary.BigEndian.PutUint32(newLoca[4*i:], uint32(len(newGlyf)))
		b := append([]byte(nil), glyph(g)...)
		components(b, func(at int) { binary.BigEndian.PutUint16(b[at:], newID[be16(b[at:])]) })
		newGlyf = append(newGlyf, b...)
		for len(newGlyf)%4 != 0 {
			newGlyf = append(newGlyf, 0)
		}
		adv := hmtx[4*min(g, nhm-1):]
		copy(newHmtx[4*i:], adv[:2])
		if g < nhm {
			copy(newHmtx[4*i+2:], hmtx[4*g+2:4*g+4])
		} else {
			copy(newHmtx[4*i+2:], hmtx[4*nhm+2*(g-nhm):])
		}
	}
	binary.BigEndian.PutUint32(newLoca[4*len(order):], uint32(len(newGlyf)))

	out := map[string][]byte{"glyf": newGlyf, "loca": newLoca, "hmtx": newHmtx}
	newHead := append([]byte(nil), head...)
	binary.BigEndian.PutUint32(newHead[8:], 0)  // checkSumAdjustment, set below
	binary.BigEndian.PutUint16(newHead[50:], 1) // long loca
	out["head"] = newHead
	newHhea := append([]byte(nil), hhea...)
	binary.BigEndian.PutUint16(newHhea[34:], uint16(len(order)))
	out["hhea"] = newHhea
	newMaxp := append([]byte(nil), maxp...)
	binary.BigEndian.PutUint16(newMaxp[4:], uint16(len(order)))
	out["maxp"] = newMaxp
	if post := tables["post"]; len(post) >= 32 {
		p := append([]byte(nil), post[:32]...)
		binary.BigEndian.PutUint32(p, 0x00030000) // version 3: no glyph names
		out["post"] = p
	}
	for _, tag := range subsetTables {
		if tables[tag] != nil {
			out[tag] = tables[tag]
		}
	}
	font, err := writeTTF(out)
	return font, newID, err
}

// writeTTF assembles a TrueType file from its tables and fixes the
// checksums.
func writeTTF(tables map[string][]byte) ([]byte, error) {
	tags := make([]string, 0, len(tables))
	for t := range tables {
		if len(t) != 4 {
			return nil, fmt.Errorf("bad table tag %q", t)
		}
		tags = append(tags, t)
	}
	sort.Strings(tags)
	n := len(tags)
	entrySelector := 0
	for 1<<(entrySelector+1) <= n {
		entrySelector++
	}
	searchRange := 16 << entrySelector
	buf := make([]byte, 12+16*n)
	binary.BigEndian.PutUint32(buf, 0x00010000)
	binary.BigEndian.PutUint16(buf[4:], uint16(n))
	binary.BigEndian.PutUint16(buf[6:], uint16(searchRange))
	binary.BigEndian.PutUint16(buf[8:], uint16(entrySelector))
	binary.BigEndian.PutUint16(buf[10:], uint16(16*n-searchRange))
	headAt := -1
	for i, t := range tags {
		body := tables[t]
		off := len(buf)
		if t == "head" {
			headAt = off
		}
		rec := buf[12+16*i:]
		copy(rec, t)
		binary.BigEndian.PutUint32(rec[4:], ttChecksum(body))
		binary.BigEndian.PutUint32(rec[8:], uint32(off))
		binary.BigEndian.PutUint32(rec[12:], uint32(len(body)))
		buf = append(buf, body...)
		for len(buf)%4 != 0 {
			buf = append(buf, 0)
		}
	}
	if headAt >= 0 {
		binary.BigEndian.PutUint32(buf[headAt+8:], 0xB1B0AFBA-ttChecksum(buf))
	}
	return buf, nil
}

func ttChecksum(b []byte) uint32 {
	var sum uint32
	for i := 0; i < len(b); i += 4 {
		var w [4]byte
		copy(w[:], b[i:])
		sum += be32(w[:])
	}
	return sum
}
