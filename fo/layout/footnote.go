package layout

import (
	"sort"

	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/fo/props"
	"github.com/tim-riep/pdx/fo/tree"
)

// separatorFlow is the flow name of the static content between the text and
// the footnotes (XSL 1.1 7.27.5).
const separatorFlow = "xsl-footnote-separator"

// footnote is an fo:footnote. Its body is laid out when the page is filled,
// because it spans the region body and not only the column of the citation.
type footnote struct {
	body *tree.Node
	p    *props.Computed // properties that the body inherits

	width areatree.Length // width for which items is laid out
	items []item
	h     areatree.Length // height of the body
	first areatree.Length // height up to the first break point
}

// footnote takes the citation of an fo:footnote into the paragraph. The body
// belongs to the page of the end of the citation.
func (pa *paragraph) footnote(n *tree.Node, p *props.Computed) error {
	for a := n.Parent; a != nil; a = a.Parent {
		pos, _ := a.Attr("absolute-position")
		if a.IsFO("static-content") || a.IsFO("marker") || a.IsFO("footnote-body") ||
			a.IsFO("block-container") && (pos == "absolute" || pos == "fixed") {
			return tree.Errorf(n, "PDX-FO-391", "fo:footnote is not allowed in %s", a.Label())
		}
	}
	ip, err := wrapperProps(p, n)
	if err != nil {
		return err
	}
	before := len(pa.pieces)
	var body *tree.Node
	for _, ch := range n.Children {
		if ch.IsFO("footnote-body") {
			body = ch
		} else if err := pa.add(ch, ip); err != nil {
			return err
		}
	}
	if body == nil {
		return tree.Errorf(n, "PDX-FO-392", "fo:footnote has no fo:footnote-body")
	}
	pa.markID(n, before)
	at := -1
	for i := len(pa.pieces) - 1; i >= before && at < 0; i-- {
		switch pa.pieces[i].kind {
		case pText, pGraphic, pEdge:
			at = i
		}
	}
	if at < 0 {
		// Without a citation an empty box holds the place.
		st, err := pa.style(n, ip, nil)
		if err != nil {
			return err
		}
		pa.pieces = append(pa.pieces, piece{kind: pEdge, st: st})
		at = len(pa.pieces) - 1
	}
	// Raised or underlined text around the citation does not apply to the body.
	inherited := *ip
	inherited.Shift, inherited.Decorations = 0, nil
	pa.pieces[at].notes = append(pa.pieces[at].notes, &footnote{body: body, p: &inherited, width: -1})
	return nil
}

// layoutNote lays out the body of a footnote for the region body of a master.
func (s *sequence) layoutNote(n *footnote, m *master) error {
	if n.width == m.body.W {
		return nil
	}
	n.width = m.body.W
	p, err := props.Compute(n.p, n.body, m.body.W)
	if err != nil {
		return err
	}
	g := newGalley(s.e, m.body.W, 0)
	ctx := &blockCtx{node: n.body, p: p}
	ctx.w = m.body.W
	g.push(ctx)
	if err := g.blocks(n.body, p); err != nil {
		return err
	}
	g.pop()
	g.finish()
	n.items = g.items
	for i := range n.items {
		// Footnotes follow each other without forced breaks.
		if it := &n.items[i]; it.kind == itPenalty && it.penalty <= penaltyForced {
			it.penalty, it.colPen, it.brk = 0, 0, ""
		}
	}
	n.h = contentHeight(n.items)
	n.first = breakColumn(n.items, 0, 0, nil).height
	return nil
}

// separator lays out the footnote separator for a page.
func (s *sequence) separator(m *master, page *areatree.Page) ([]item, error) {
	sc, ok := s.statics[separatorFlow]
	if !ok {
		return nil, nil
	}
	p, err := props.Compute(s.props, sc, m.body.W)
	if err != nil {
		return nil, err
	}
	no := s.e.pageNo + 1
	if page != nil {
		no = page.Number
	}
	g := newGalley(s.e, m.body.W, no)
	g.page = page
	if err := g.blocks(sc, p); err != nil {
		return nil, err
	}
	g.finish()
	return g.items, nil
}

// separatorHeight returns the height of the footnote separator.
func (s *sequence) separatorHeight(m *master) (areatree.Length, error) {
	if s.statics[separatorFlow] == nil {
		return 0, nil
	}
	if h, ok := s.sepH[m]; ok {
		return h, nil
	}
	items, err := s.separator(m, nil)
	if err != nil {
		return 0, err
	}
	h := contentHeight(items)
	if s.sepH == nil {
		s.sepH = map[*master]areatree.Length{}
	}
	s.sepH[m] = h
	return h, nil
}

// placeNotes places the footnotes at the bottom of the region body.
func (s *sequence) placeNotes(m *master, notes []item, region *areatree.Container) error {
	if len(notes) == 0 {
		return nil
	}
	sepH, err := s.separatorHeight(m)
	if err != nil {
		return err
	}
	h := contentHeight(notes)
	ref := m.body
	ref.H = min(h+sepH, m.body.H)
	ref.Y = m.body.Y + m.body.H - ref.H
	sep, err := s.separator(m, s.page)
	if err != nil {
		return err
	}
	if len(sep) > 0 {
		if err := newPlacer(s.e, s.page, ref, region).place(sep); err != nil {
			return err
		}
	}
	ref.Y, ref.H = ref.Y+sepH, ref.H-sepH
	return newPlacer(s.e, s.page, ref, region).place(notes)
}

// notes collects the footnotes in slice k of a row.
func (r *rowLayout) notes(k int) []*footnote {
	type cited struct {
		note *footnote
		y    areatree.Length
	}
	var found []cited
	for _, c := range r.cells {
		items := c.items
		if c.rowSpan == 1 {
			top := r.sepV + c.inset[areatree.Top]
			a := max(r.slices[k]+r.skip[k]-top, 0)
			b := r.slices[k+1] - top
			if r.slices[k+1] == r.h {
				b = c.contentH
			}
			items = c.cellRange(a, b)
		} else if k > 0 {
			continue
		}
		y := areatree.Length(0)
		for _, it := range items {
			for _, n := range it.notes {
				found = append(found, cited{n, y})
			}
			if it.kind != itPenalty {
				y += it.h
			}
		}
	}
	// The footnotes follow the lines of the row, not its cells.
	sort.SliceStable(found, func(i, j int) bool { return found[i].y < found[j].y })
	var out []*footnote
	for _, f := range found {
		out = append(out, f.note)
	}
	return out
}

// pageNotes returns the footnotes of a slice. A footer that repeats on every
// page is first seen on the page where the body begins, its footnotes stand
// there and not on the last page.
func (r *rowLayout) pageNotes(k int) []*footnote {
	t := r.tbl
	if t == nil || t.omitFooter || t.firstBody == nil {
		return r.notes(k)
	}
	if r.sec == secFooter {
		return nil
	}
	if r != t.firstBody || k > 0 || r.base > 0 {
		return r.notes(k)
	}
	var out []*footnote
	for _, f := range t.footer {
		for i := 0; i+1 < len(f.slices); i++ {
			out = append(out, f.notes(i)...)
		}
	}
	return append(out, r.notes(k)...)
}
