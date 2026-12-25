package fopcompare

import (
	"context"
	"fmt"
	"image"
	"math"
	"regexp"
	"strings"

	"github.com/tim-riep/pdx/areatree"
)

// LineDiff is a differing line.
type LineDiff struct {
	Page     int
	PDX, FOP string // text, empty if the line is missing on one side
	DX, DY   float64
}

// BlockDiff is a block with a differing position.
type BlockDiff struct {
	Page               int
	FirstLine          string
	DTop, DBottom      float64
	LinesPDX, LinesFOP int
}

// PageDiff is the result of the pixel comparison of a page.
type PageDiff struct {
	Page  int
	Ratio float64
}

// Report is the result of a comparison.
type Report struct {
	Name               string
	Tol                Tolerance
	PagesPDX, PagesFOP int
	LinesCompared      int
	Lines              []LineDiff
	BlocksCompared     int
	Blocks             []BlockDiff
	Pixels             []PageDiff
}

// OK reports whether all comparisons lie within the tolerance.
func (r *Report) OK() bool {
	if r.PagesPDX != r.PagesFOP || len(r.Lines) > 0 || len(r.Blocks) > 0 {
		return false
	}
	for _, p := range r.Pixels {
		if p.Ratio > r.Tol.MaxPixelRatio {
			return false
		}
	}
	return true
}

// String summarizes the report.
func (r *Report) String() string {
	var b strings.Builder
	state := "within the tolerance"
	if !r.OK() {
		state = "DEVIATING"
	}
	fmt.Fprintf(&b, "%s: %s (pages pdx %d, FOP %d, %d lines compared, %d deviating, %d blocks compared, %d deviating)\n",
		r.Name, state, r.PagesPDX, r.PagesFOP, r.LinesCompared, len(r.Lines), r.BlocksCompared, len(r.Blocks))
	for i, l := range r.Lines {
		if i == 10 {
			fmt.Fprintf(&b, "  and %d more lines\n", len(r.Lines)-10)
			break
		}
		switch {
		case l.PDX == "":
			fmt.Fprintf(&b, "  page %d: line only in FOP: %q\n", l.Page, l.FOP)
		case l.FOP == "":
			fmt.Fprintf(&b, "  page %d: line only in pdx: %q\n", l.Page, l.PDX)
		default:
			fmt.Fprintf(&b, "  page %d: %q shifted by %.2f pt horizontally, %.2f pt vertically\n", l.Page, l.PDX, l.DX, l.DY)
		}
	}
	for i, bl := range r.Blocks {
		if i == 10 {
			fmt.Fprintf(&b, "  and %d more blocks\n", len(r.Blocks)-10)
			break
		}
		fmt.Fprintf(&b, "  page %d: block %q top %.2f pt, bottom %.2f pt, lines pdx %d FOP %d\n",
			bl.Page, short(bl.FirstLine), bl.DTop, bl.DBottom, bl.LinesPDX, bl.LinesFOP)
	}
	for _, p := range r.Pixels {
		mark := ""
		if p.Ratio > r.Tol.MaxPixelRatio {
			mark = " (above the limit)"
		}
		fmt.Fprintf(&b, "  page %d: %.3f %% deviating pixels%s\n", p.Page, p.Ratio*100, mark)
	}
	return b.String()
}

func short(s string) string {
	r := []rune(s)
	if len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return s
}

// Compare compares the output of pdx with that of FOP.
func Compare(ctx context.Context, name string, pdxPDF []byte, pdxTree *areatree.Document, fop *FOPResult, tol Tolerance) (*Report, error) {
	r := &Report{Name: name, Tol: tol}
	pl, pn, err := Lines(ctx, pdxPDF)
	if err != nil {
		return nil, err
	}
	fl, fn, err := Lines(ctx, fop.PDF)
	if err != nil {
		return nil, err
	}
	r.PagesPDX, r.PagesFOP = pn, fn
	fb, fal, _, err := ParseAreaTreeLines(fop.AreaTree)
	if err != nil {
		return nil, fmt.Errorf("FOP area tree: %w", err)
	}
	// Text and vertical position (baseline) come from the area trees.
	// Poppler derives line top edges from the /Ascent of the FontDescriptor,
	// which the two engines write differently, and orders lines by its own
	// reading order. Horizontally Poppler is reliable and provides X.
	compareLines(r, withX(PDXLines(pdxTree), pl), withX(fal, fl), tol)
	compareBlocks(r, PDXBlocks(pdxTree), fb, tol)

	pp, err := Rasterize(ctx, pdxPDF, tol.DPI)
	if err != nil {
		return nil, err
	}
	fp, err := Rasterize(ctx, fop.PDF, tol.DPI)
	if err != nil {
		return nil, err
	}
	for i := 0; i < min(len(pp), len(fp)); i++ {
		r.Pixels = append(r.Pixels, PageDiff{Page: i + 1, Ratio: PixelDiff(pp[i], fp[i], tol)})
	}
	return r, nil
}

// cmpLine is a line for the comparison. HasX is set if Poppler found a line
// with the same text.
type cmpLine struct {
	Page int
	Text string
	X, Y float64
	HasX bool
}

// leaderDots recognizes dot sequences from fo:leader. Without leader-alignment
// the number of dots is up to the implementation (XSL 1.1 7.21.1), so the
// comparison only checks that a dot sequence is present.
var leaderDots = regexp.MustCompile(`\.{4,}`)

// Norm normalizes a line text for the comparison.
func Norm(s string) string { return norm(s) }

// sameText equates characters that look the same. FOP hyphenates with
// U+002D, pdx with U+2010 (XSL 1.1 7.10.3).
var sameText = strings.NewReplacer("\u00a0", " ", "\u2010", "-")

func norm(s string) string {
	s = leaderDots.ReplaceAllString(s, "....")
	return strings.Join(strings.Fields(sameText.Replace(s)), " ")
}

// withX adds X from Poppler to lines from the area tree, matched by
// page, text and occurrence.
// Nearest returns the index of the line whose height best matches the
// baseline. With equal distance the earlier line wins.
func Nearest(q []Line, baseline float64) int {
	best, bestD := 0, math.Inf(1)
	for i, l := range q {
		d := 0.0
		switch {
		case baseline < l.Y:
			d = l.Y - baseline
		case baseline > l.Y+l.H:
			d = baseline - l.Y - l.H
		}
		if d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

func withX(at []ATLine, pl []Line) []cmpLine {
	type key struct {
		page int
		text string
	}
	xs := map[key][]Line{}
	for _, l := range pl {
		k := key{l.Page, norm(l.Text)}
		xs[k] = append(xs[k], l)
	}
	var out []cmpLine
	for _, l := range at {
		// Lines without text (such as only an image) are checked through their
		// blocks and the pixel comparison.
		if norm(l.Text) == "" {
			continue
		}
		k := key{l.Page, norm(l.Text)}
		c := cmpLine{Page: l.Page, Text: norm(l.Text), Y: l.Baseline}
		// The same text can appear several times on a page, for example in the
		// flow and in the static-content.
		if q := xs[k]; len(q) > 0 {
			best := Nearest(q, l.Baseline)
			c.X, c.HasX = q[best].X, true
			xs[k] = append(q[:best:best], q[best+1:]...)
		}
		out = append(out, c)
	}
	return out
}

// PDXLines reads the lines with baseline from the area tree of pdx.
func PDXLines(d *areatree.Document) []ATLine {
	var out []ATLine
	for pi, p := range d.Pages {
		pageIdx := pi + 1
		areatree.Walk(p.Areas, func(a areatree.Area) bool {
			c, ok := a.(*areatree.Container)
			if !ok || c.Kind != areatree.KindLine {
				return true
			}
			base, x := -1.0, 0.0
			areatree.Walk(c.Children, func(a areatree.Area) bool {
				if g, ok := a.(*areatree.GlyphRun); ok && base < 0 {
					// The start is the first visible glyph, as with Poppler.
					ox, blank := g.Origin.X, true
					for _, gl := range g.Glyphs {
						if strings.TrimSpace(gl.Text) != "" || gl.Text == "" {
							blank = false
							break
						}
						ox += gl.Advance
					}
					if blank {
						return true
					}
					base, x = g.Origin.Y.Pt(), ox.Pt()
				}
				return true
			})
			if base >= 0 {
				out = append(out, ATLine{Page: pageIdx, Text: lineText(c), Baseline: base, X: x, HasX: true})
			}
			return false
		})
	}
	return out
}

// compareLines matches the lines per page by text and occurrence and
// compares the positions of the pairs.
func compareLines(r *Report, pdx, fop []cmpLine, tol Tolerance) {
	type key struct {
		page int
		text string
	}
	rest := map[key][]cmpLine{}
	var order []key
	for _, l := range fop {
		k := key{l.Page, l.Text}
		if _, ok := rest[k]; !ok {
			order = append(order, k)
		}
		rest[k] = append(rest[k], l)
	}
	for _, a := range pdx {
		k := key{a.Page, a.Text}
		q := rest[k]
		if len(q) == 0 {
			r.Lines = append(r.Lines, LineDiff{Page: a.Page, PDX: a.Text})
			continue
		}
		b := q[0]
		rest[k] = q[1:]
		r.LinesCompared++
		dy := a.Y - b.Y
		dx := 0.0
		if a.HasX && b.HasX {
			dx = a.X - b.X
		}
		if math.Abs(dx) > tol.Position || math.Abs(dy) > tol.Position {
			r.Lines = append(r.Lines, LineDiff{Page: a.Page, PDX: a.Text, FOP: b.Text, DX: dx, DY: dy})
		}
	}
	for _, k := range order {
		for _, b := range rest[k] {
			r.Lines = append(r.Lines, LineDiff{Page: b.Page, FOP: b.Text})
		}
	}
}

func onPage(ls []Line, p int) []Line {
	var out []Line
	for _, l := range ls {
		if l.Page == p {
			out = append(out, l)
		}
	}
	return out
}

// lcs returns the index pairs of a longest common subsequence.
func lcs(n, m int, eq func(i, j int) bool) [][2]int {
	t := make([][]int, n+1)
	for i := range t {
		t[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if eq(i, j) {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	var out [][2]int
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case eq(i, j):
			out = append(out, [2]int{i, j})
			i++
			j++
		case t[i+1][j] >= t[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// PDXBlocks reads the blocks with their own lines from the area tree of pdx.
func PDXBlocks(d *areatree.Document) []Block {
	var out []Block
	for pi, p := range d.Pages {
		pageIdx := pi + 1
		var visit func(areas []areatree.Area)
		visit = func(areas []areatree.Area) {
			for _, a := range areas {
				c, ok := a.(*areatree.Container)
				if !ok {
					continue
				}
				if c.Kind == areatree.KindBlock {
					b := Block{Page: pageIdx, Top: -1}
					for _, ch := range c.Children {
						if l, ok := ch.(*areatree.Container); ok && l.Kind == areatree.KindLine {
							if b.Lines == 0 {
								b.FirstLine, b.Top = lineText(l), l.Y.Pt()
							}
							b.Lines++
							b.Bottom = (l.Y + l.H).Pt()
						}
					}
					if b.Lines > 0 {
						out = append(out, b)
					}
				}
				visit(c.Children)
			}
		}
		visit(p.Areas)
	}
	return out
}

func lineText(l *areatree.Container) string {
	var b strings.Builder
	areatree.Walk(l.Children, func(a areatree.Area) bool {
		if g, ok := a.(*areatree.GlyphRun); ok {
			for _, gl := range g.Glyphs {
				b.WriteString(gl.Text)
			}
		}
		return true
	})
	return strings.Join(strings.Fields(b.String()), " ")
}

func compareBlocks(r *Report, pdx, fop []Block, tol Tolerance) {
	pairs := lcs(len(pdx), len(fop), func(i, j int) bool {
		return pdx[i].Page == fop[j].Page && pdx[i].FirstLine == fop[j].FirstLine
	})
	for _, pr := range pairs {
		a, b := pdx[pr[0]], fop[pr[1]]
		r.BlocksCompared++
		dt, db := a.Top-b.Top, a.Bottom-b.Bottom
		if math.Abs(dt) > tol.Position || math.Abs(db) > tol.Position || a.Lines != b.Lines {
			r.Blocks = append(r.Blocks, BlockDiff{Page: a.Page, FirstLine: a.FirstLine, DTop: dt, DBottom: db, LinesPDX: a.Lines, LinesFOP: b.Lines})
		}
	}
}

// PixelDiff returns the share of pixels that have no partner with a gray
// value distance up to GrayDelta in any neighboring pixel within radius
// Shift. The check runs in both directions.
func PixelDiff(a, b *image.Gray, tol Tolerance) float64 {
	w := min(a.Bounds().Dx(), b.Bounds().Dx())
	h := min(a.Bounds().Dy(), b.Bounds().Dy())
	if w == 0 || h == 0 {
		return 1
	}
	bad := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !near(a, b, x, y, tol) || !near(b, a, x, y, tol) {
				bad++
			}
		}
	}
	return float64(bad) / float64(w*h)
}

func near(a, b *image.Gray, x, y int, tol Tolerance) bool {
	va := int(a.GrayAt(a.Bounds().Min.X+x, a.Bounds().Min.Y+y).Y)
	for dy := -tol.Shift; dy <= tol.Shift; dy++ {
		for dx := -tol.Shift; dx <= tol.Shift; dx++ {
			px, py := b.Bounds().Min.X+x+dx, b.Bounds().Min.Y+y+dy
			if !(image.Point{px, py}.In(b.Bounds())) {
				continue
			}
			vb := int(b.GrayAt(px, py).Y)
			if abs(va-vb) <= tol.GrayDelta {
				return true
			}
		}
	}
	return false
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
