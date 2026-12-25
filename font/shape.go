package font

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/boxesandglue/textshape/ot"
	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/msg"
)

// ShapeOptions controls shaping.
type ShapeOptions struct {
	// Features toggles OpenType features, such as "-liga" or "smcp".
	// If not given, the textshape defaults apply (kern, liga and others).
	Features []string
}

// MissingGlyphError reports characters the font does not contain. PDF/A
// forbids the use of the .notdef glyph, so this is an error.
type MissingGlyphError struct {
	Font  string
	Runes []rune
}

func (e *MissingGlyphError) Error() string { return msg.Join(e.MessageCode(), e.MessageText()) }

// MessageText implements msg.Coded.
func (e *MissingGlyphError) MessageText() string {
	parts := make([]string, len(e.Runes))
	for i, r := range e.Runes {
		parts[i] = fmt.Sprintf("U+%04X %q", r, r)
	}
	return fmt.Sprintf("font %s lacks the characters %s", e.Font, strings.Join(parts, ", "))
}

// MessageCode implements msg.Coded.
func (e *MissingGlyphError) MessageCode() string { return "PDX-FONT-190" }

// Shape shapes text at a font size into positioned glyphs. The first
// glyph of a cluster carries the text of the cluster, subsequent glyphs stay empty.
// Text always runs left to right, characters of scripts from right to left are
// an error.
func (f *Face) Shape(text string, size areatree.Length, opts ShapeOptions) (glyphs []areatree.Glyph, err error) {
	defer func() {
		if r := recover(); r != nil {
			glyphs, err = nil, msg.Errorf("PDX-FONT-114", "shaping with %s failed: %v", f.PostScript, r)
		}
	}()
	if text == "" {
		return nil, nil
	}
	runes := []rune(text)
	for _, r := range runes {
		if RightToLeft(r) {
			return nil, msg.Errorf("PDX-FONT-117", "text from right to left is not supported, found U+%04X in %q", r, text)
		}
	}
	var missing []rune
	for _, r := range runes {
		if isIgnorable(r) {
			continue
		}
		if !f.HasRune(r) && !containsRune(missing, r) {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		return nil, &MissingGlyphError{Font: f.PostScript, Runes: missing}
	}

	buf := ot.NewBuffer()
	buf.AddString(text)
	buf.SetDirection(ot.DirectionLTR)
	buf.GuessSegmentProperties()
	buf.Flags = ot.BufferFlagBOT | ot.BufferFlagEOT | ot.BufferFlagRemoveDefaultIgnorables
	var feats []ot.Feature
	if len(opts.Features) > 0 {
		feats = ot.ParseFeatures(strings.Join(opts.Features, ","))
	}
	sh, err := f.shaper()
	if err != nil {
		return nil, msg.Errorf("PDX-FONT-115", "shaper for %s: %w", f.PostScript, err)
	}
	sh.Shape(buf, feats)
	f.shapers.Put(sh)

	// Determine cluster boundaries so that every glyph gets its text.
	starts := make([]int, 0, len(buf.Info))
	seen := map[int]bool{}
	for _, gi := range buf.Info {
		if !seen[gi.Cluster] {
			seen[gi.Cluster] = true
			starts = append(starts, gi.Cluster)
		}
	}
	sort.Ints(starts)
	clusterEnd := map[int]int{}
	for i, s := range starts {
		end := len(runes)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		clusterEnd[s] = end
	}

	scale := float64(size) / f.upem
	out := make([]areatree.Glyph, len(buf.Info))
	done := map[int]bool{}
	for i, gi := range buf.Info {
		if gi.GlyphID == 0 {
			return nil, &MissingGlyphError{Font: f.PostScript, Runes: []rune{runeAt(runes, gi.Cluster)}}
		}
		p := buf.Pos[i]
		g := areatree.Glyph{
			ID:      uint16(gi.GlyphID),
			Advance: areatree.Length(math.Round(float64(p.XAdvance) * scale)),
			XOffset: areatree.Length(math.Round(float64(p.XOffset) * scale)),
			YOffset: areatree.Length(math.Round(-float64(p.YOffset) * scale)), // area tree: y downward
		}
		if !done[gi.Cluster] {
			done[gi.Cluster] = true
			g.Text = string(runes[gi.Cluster:clusterEnd[gi.Cluster]])
		}
		out[i] = g
	}
	return out, nil
}

// RightToLeft reports whether a character makes text run from right to left:
// the Unicode blocks whose characters have the bidirectional class R, AL or AN
// (Hebrew, Arabic, Syriac and others) and the control characters for this
// direction.
func RightToLeft(r rune) bool {
	switch {
	case r < 0x0590:
		return false
	case r <= 0x08ff, r >= 0xfb1d && r <= 0xfdff, r >= 0xfe70 && r <= 0xfefe,
		r >= 0x10800 && r <= 0x10fff, r >= 0x1e800 && r <= 0x1efff:
		return true
	}
	return r == 0x200f || r == 0x202b || r == 0x202e || r == 0x2067
}

// Metrics returns ascent, descent (positive) and line spacing of the font at
// a given size.
func (f *Face) Metrics(size areatree.Length) (ascent, descent, lineGap areatree.Length) {
	s := float64(size) / f.upem
	return areatree.Length(math.Round(float64(f.Ascender) * s)),
		areatree.Length(math.Round(-float64(f.Descender) * s)),
		areatree.Length(math.Round(float64(f.LineGap) * s))
}

func isIgnorable(r rune) bool {
	return r == 0x200b || r == 0x200c || r == 0x200d || r == 0x00ad || r == 0xfeff
}

func containsRune(rs []rune, r rune) bool {
	for _, x := range rs {
		if x == r {
			return true
		}
	}
	return false
}

func runeAt(rs []rune, i int) rune {
	if i >= 0 && i < len(rs) {
		return rs[i]
	}
	return 0xfffd
}
