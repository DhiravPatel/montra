package render

import (
	"fmt"
	"math"
	"strings"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// Text in a PDF is shaped with go-text/typesetting (a Go port of HarfBuzz,
// ADR-068), so Devanagari conjuncts, reordered matras and mark positions
// come out as a browser would draw them. Each run picks Noto Sans
// Devanagari for Devanagari script and Noto Sans otherwise (falling back to
// whichever font has the character).
//
// Glyphs are written with Identity-H CIDs that this file allocates per
// document: one CID per (glyph, advance, text) combination. The CID's
// width carries the shaped advance (kerning and mark offsets included),
// so a run is a single Tj, and its ToUnicode entry carries the text the
// glyph stands for. Within a cluster the cluster's characters are handed
// to its glyphs in order, so text extraction and copy-paste return the
// characters in logical order even where shaping reorders glyphs (the
// short i matra is drawn before its consonant).

// unitsPerEm is the shaping scale: advances come out in 1/1000 em, the
// unit of PDF glyph widths.
const unitsPerEm = 1000

// sGlyph is one shaped glyph.
type sGlyph struct {
	font            int
	gid             uint16
	adv, xOff, yOff float64 // 1/1000 em
	text            string  // the characters it stands for in extracted text
	cluster         int     // rune index of its cluster, -1 inside a cluster
}

// shapedText is a shaped single line.
type shapedText struct {
	runes  []rune
	glyphs []sGlyph
	width  float64 // 1/1000 em
}

// widthAt is the width in points at the given font size.
func (s *shapedText) widthAt(size float64) float64 { return s.width * size / unitsPerEm }

type shapeKey struct {
	s    string
	bold bool
}

type cidKey struct {
	gid   uint16
	width int
	text  string
}

// fontUse is the CIDs one font uses in a document; CID n is keys[n-1].
type fontUse struct {
	ids   map[cidKey]uint16
	keys  []cidKey
	byGID map[uint16]uint16
}

// fontmap picks the face for a rune: Devanagari runs use the Devanagari
// font, anything else Noto Sans, then whichever has the glyph.
type fontmap struct {
	latin, deva *font.Face
	script      language.Script
}

func (m *fontmap) SetScript(s language.Script) { m.script = s }

func (m *fontmap) ResolveFace(r rune) *font.Face {
	if m.script == language.Devanagari {
		if _, ok := m.deva.NominalGlyph(r); ok {
			return m.deva
		}
	}
	if _, ok := m.latin.NominalGlyph(r); ok {
		return m.latin
	}
	if _, ok := m.deva.NominalGlyph(r); ok {
		return m.deva
	}
	return m.latin
}

// textEngine shapes and draws the text of one PDF. It is not safe for
// concurrent use (font faces cache lookups).
type textEngine struct {
	shaper  shaping.HarfbuzzShaper
	seg     shaping.Segmenter
	maps    [2]*fontmap // regular, bold
	faceIdx map[*font.Face]int
	cache   map[shapeKey]*shapedText
	used    [numFonts]*fontUse
	space   [numFonts]uint16 // each font's space glyph
}

func newTextEngine() (*textEngine, error) {
	if err := loadFonts(); err != nil {
		return nil, err
	}
	e := &textEngine{faceIdx: map[*font.Face]int{}, cache: map[shapeKey]*shapedText{}}
	var faces [numFonts]*font.Face
	for i, f := range pdfFonts {
		faces[i] = font.NewFace(f.font)
		e.faceIdx[faces[i]] = i
		if gid, ok := faces[i].NominalGlyph(' '); ok && gid <= math.MaxUint16 {
			e.space[i] = uint16(gid)
		}
	}
	e.maps[0] = &fontmap{latin: faces[fontSans], deva: faces[fontDeva]}
	e.maps[1] = &fontmap{latin: faces[fontSansBold], deva: faces[fontDevaBold]}
	return e, nil
}

// clean turns control characters into spaces (a cell is one line).
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7F && r < 0xA0) || r == ' ' || r == ' ' {
			return ' '
		}
		return r
	}, s)
}

// shape shapes s in the regular or bold style.
func (e *textEngine) shape(s string, bold bool) *shapedText {
	key := shapeKey{s, bold}
	if st, ok := e.cache[key]; ok {
		return st
	}
	st := &shapedText{runes: []rune(clean(s))}
	e.cache[key] = st
	if len(st.runes) == 0 {
		return st
	}
	fm := e.maps[0]
	if bold {
		fm = e.maps[1]
	}
	inputs := e.seg.Split(shaping.Input{Text: st.runes, RunEnd: len(st.runes), Direction: di.DirectionLTR, Size: fixed.I(unitsPerEm)}, fm)
	seen := map[int]bool{}
	for _, in := range inputs {
		out := e.shaper.Shape(in)
		fi := e.faceIdx[in.Face]
		gs := out.Glyphs
		for i := 0; i < len(gs); {
			c := gs[i].TextIndex()
			j := i + 1
			for j < len(gs) && gs[j].TextIndex() == c {
				j++
			}
			var cl []rune
			if !seen[c] && c >= 0 && c < len(st.runes) {
				cl = st.runes[c:min(c+max(gs[i].RunesCount(), 1), len(st.runes))]
				seen[c] = true
			}
			n := j - i
			for k := i; k < j; k++ {
				lo, hi := (k-i)*len(cl)/n, (k-i+1)*len(cl)/n
				g := gs[k]
				sg := sGlyph{font: fi, adv: float64(g.Advance) / 64, xOff: float64(g.XOffset) / 64, yOff: float64(g.YOffset) / 64,
					text: string(cl[lo:hi]), cluster: -1}
				if k == i {
					sg.cluster = c
				}
				if g.GlyphID > math.MaxUint16 {
					// A space the font lacks (font.EmptyGlyph): draw the
					// font's ordinary space with the shaped advance.
					sg.gid = e.space[fi]
				} else {
					sg.gid = uint16(g.GlyphID)
				}
				st.glyphs = append(st.glyphs, sg)
				st.width += sg.adv
			}
			i = j
		}
	}
	return st
}

// fit shapes s and, when it is wider than width points at size, cuts it
// at a cluster boundary and appends an ellipsis.
func (e *textEngine) fit(s string, width, size float64, bold bool) *shapedText {
	st := e.shape(s, bold)
	if st.widthAt(size) <= width+1e-9 {
		return st
	}
	limit := width * unitsPerEm / size
	type cut struct {
		at  int
		acc float64
	}
	var cuts []cut
	acc := 0.0
	for _, g := range st.glyphs {
		if g.cluster > 0 {
			cuts = append(cuts, cut{g.cluster, acc})
		}
		acc += g.adv
	}
	ell := e.shape("…", bold).width
	for i := len(cuts) - 1; i >= 0; i-- {
		if cuts[i].acc+ell > limit {
			continue
		}
		try := e.shape(string(st.runes[:cuts[i].at])+"…", bold)
		if try.widthAt(size) <= width+1e-9 {
			return try
		}
	}
	if ell <= limit {
		return e.shape("…", bold)
	}
	return e.shape("", bold)
}

// cid returns the document CID for a glyph of font f drawn with the given
// width (1/1000 em) standing for text.
func (e *textEngine) cid(f int, gid uint16, width float64, text string) uint16 {
	u := e.used[f]
	if u == nil {
		u = &fontUse{ids: map[cidKey]uint16{}, byGID: map[uint16]uint16{}}
		e.used[f] = u
	}
	k := cidKey{gid, int(math.Round(width)), text}
	if id, ok := u.ids[k]; ok {
		return id
	}
	if len(u.keys) >= math.MaxUint16-1 {
		// Out of CIDs (never in practice): reuse the glyph's first CID, so
		// it draws, possibly with a slightly different advance.
		if id, ok := u.byGID[gid]; ok {
			return id
		}
		return 0
	}
	u.keys = append(u.keys, k)
	id := uint16(len(u.keys))
	u.ids[k] = id
	if _, ok := u.byGID[gid]; !ok {
		u.byGID[gid] = id
	}
	return id
}

// draw writes a BT…ET block that draws st at size with its origin at
// (x, y) along the baseline direction (cos, sin).
func (e *textEngine) draw(c *strings.Builder, st *shapedText, size, x, y, cos, sin float64) {
	if len(st.glyphs) == 0 {
		return
	}
	scale := size / unitsPerEm
	c.WriteString("BT\n")
	curFont, curRise := -1, 0.0
	pen := 0.0
	prevStart := math.Inf(-1)
	gs := st.glyphs
	for i := 0; i < len(gs); {
		// A segment shares the font and the vertical offset.
		j := i + 1
		for j < len(gs) && gs[j].font == gs[i].font && gs[j].yOff == gs[i].yOff {
			j++
		}
		if gs[i].font != curFont {
			curFont = gs[i].font
			fmt.Fprintf(c, "/F%d %s Tf\n", curFont+1, num(size))
		}
		if rise := gs[i].yOff * scale; rise != curRise {
			curRise = rise
			fmt.Fprintf(c, "%s Ts\n", num(rise))
		}
		start := (pen + gs[i].xOff) * scale
		if start <= prevStart {
			start = prevStart + 0.01 // keeps segments in order for text extraction
		}
		prevStart = start
		fmt.Fprintf(c, "%s %s %s %s %s %s Tm <", num(cos), num(sin), num(-sin), num(cos), num(x+start*cos), num(y+start*sin))
		for k := i; k < j; k++ {
			g := gs[k]
			w := g.adv - g.xOff
			if k+1 < j {
				w += gs[k+1].xOff
			}
			fmt.Fprintf(c, "%04X", e.cid(g.font, g.gid, w, g.text))
			pen += g.adv
		}
		c.WriteString("> Tj\n")
		i = j
	}
	c.WriteString("ET\n")
}

// num formats a number for a content stream: at most 3 decimals, no
// trailing zeros.
func num(v float64) string {
	s := fmt.Sprintf("%.3f", v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}
