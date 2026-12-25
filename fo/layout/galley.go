package layout

import (
	"strings"

	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/fo/props"
	"github.com/tim-riep/pdx/fo/tree"
)

// The galley is the vertical sequence of a flow in the box-glue-penalty model:
// boxes (lines, top and bottom edges of blocks, anchors of absolute
// containers), glue (spaces, discarded at the start of a page) and penalties
// (break points with costs). The page break only chooses between
// penalties. Two boxes are always separated by a penalty, a glue always
// follows a penalty so that a break discards the space after it.

type itemKind uint8

const (
	itBox itemKind = iota
	itGlue
	itPenalty
)

const (
	// penaltyForced forces a break.
	penaltyForced = -1 << 30
	// penaltyInf forbids a break as long as there is an alternative.
	penaltyInf = 1 << 30
)

type edgeKind uint8

const (
	edgeNone edgeKind = iota
	edgeTop
	edgeBottom
)

// ordinal is the position of a box in the flow, independent of the width:
// major counts edges, anchors and paragraphs, minor is, for lines, the first
// piece of the paragraph in the line.
type ordinal struct {
	major, minor int
}

// resumePoint is the position in the content of a cell at which a broken
// row continues after a width change: the ordinal of the first box in
// the galley of the cell and, if this box is itself a line, its positions.
type resumePoint struct {
	ord   ordinal
	cells []resumePoint
}

// doneOrd stands for a cell whose content has already been fully placed.
var doneOrd = ordinal{major: 1 << 30}

func (o ordinal) less(p ordinal) bool {
	return o.major < p.major || o.major == p.major && o.minor < p.minor
}

// item is an entry of the galley.
type item struct {
	ord  ordinal
	kind itemKind
	h    areatree.Length
	// keep is, for spaces, the part that is retained at the start of a
	// page (conditionality retain).
	keep areatree.Length
	// shrink is, for spaces, how much they may be shrunk down to the
	// minimum.
	shrink  areatree.Length
	penalty int
	// colPen is the penalty for a break between the columns of a page.
	colPen int
	// path holds the enclosing blocks from outside to inside. For edges
	// the block of the edge is included.
	path []*blockCtx
	edge edgeKind
	// brk is page, odd-page or even-page for forced breaks.
	brk string
	// seq is the index of the box in the galley.
	seq    int
	line   *lineBox
	anchor *absAnchor
	// row and slice are set for slices of table rows and list items,
	// resume for slices after the first.
	row    *rowLayout
	slice  int
	resume []resumePoint
	// notes are the footnotes cited in the box.
	notes []*footnote
	// wraps are the fo:wrapper elements that contain the box.
	wraps []*wrapCtx
	// span is set for content that spans all columns. runEnd is the index
	// after the entries with the same span.
	span   bool
	runEnd int
	// balance is set if an empty block that spans all columns follows, its
	// only effect is to balance the columns before it.
	balance bool
}

// wrapCtx is an fo:wrapper among blocks. It generates no area, but carries
// an ID and markers.
type wrapCtx struct {
	node        *tree.Node
	markers     markerSet
	first, last int
}

// blockCtx describes a block independent of the page. x and w are the
// padding box relative to the left edge of the reference area.
type blockCtx struct {
	node *tree.Node
	p    *props.Computed
	x, w areatree.Length
	// keep is the strength of keep-together as a penalty.
	keep keepPair
	// markers are the fo:marker elements of the block, first and last the indices
	// of its first and last box in the galley.
	markers     markerSet
	first, last int
	// ids are IDs of empty inline elements in the block. They apply to the page
	// on which the block starts.
	ids []string
}

// lineBox is a laid out line. The areas have x relative to the left
// edge of the reference area and y relative to the top edge of the line.
type lineBox struct {
	h        areatree.Length
	w        areatree.Length
	x        areatree.Length
	areas    []areatree.Area
	deferred []deferredRun
	// ids are the IDs of inline elements with content in this line.
	ids []string
	// notes are the footnotes cited in this line.
	notes []*footnote
}

// deferredRun is a page number in the flow that is only known when the
// page is placed. index refers to the glyph run in lineBox.areas.
type deferredRun struct {
	index    int
	node     *tree.Node
	st       *style
	reserved areatree.Length
	// ref is the target ID for page citations, last selects the last page.
	ref  string
	last bool
}

// absAnchor carries an absolutely positioned container through the galley.
// Its content is only laid out on the page on which the anchor lands.
type absAnchor struct {
	node *tree.Node
	p    *props.Computed
	// page is the page for fo:retrieve-marker in fo:static-content.
	page *areatree.Page
}

// galley generates the entries for a reference area of width refW.
type galley struct {
	e    *engine
	refW areatree.Length
	// refX is the content start of the reference area, refProps its
	// properties, while an fo:block-container in the flow is being laid out.
	refX     areatree.Length
	refProps *props.Computed
	pageNo   int // 0 as long as the page is not known (flow)
	items    []item
	stack    []*blockCtx
	// leadKeep is a keep-with-previous before the first content.
	leadKeep int
	// spaces are the spaces of the current sequence (space-after and
	// space-before of consecutive blocks), resolved according to XSL 1.1
	// 4.3.1 at the next content.
	spaces []spaceSpec
	major  int     // counter for ordinal
	skip   ordinal // boxes before it are dropped (rebuild after width change)
	// resume gives, on rebuild for the row at skip, per cell the position
	// from which its content is laid out again.
	resume []resumePoint

	// Keeps and breaks pending for the next penalty.
	keepNext keepPair
	keepPrev keepPair
	brk      string
	lastPath []*blockCtx // path of the last box

	// page is the page for static content (for fo:retrieve-marker),
	// tbl the table when re-laying out header and footer (fo:retrieve-table-marker).
	page *areatree.Page
	tbl  *tableCtx

	// wraps are the open fo:wrapper elements, pending the closed ones without
	// a box. They belong to the next box.
	wraps, pending []*wrapCtx
	// fullW and colW are the width of the region and of a column in a flow
	// with several columns, span is set while content spans all of them.
	fullW, colW areatree.Length
	span        bool
}

// push opens a block: keep-together, keep-with-previous and
// break-before take effect from here.
func (g *galley) push(ctx *blockCtx) {
	n := ctx.node
	ctx.keep = keepOf(n, "keep-together")
	ctx.markers = collectMarkers(n)
	ctx.first, ctx.last = -1, -1
	g.keepPrev = g.keepPrev.max(keepOf(n, "keep-with-previous"))
	if b := breakValue(n, "break-before"); b != "" {
		g.brk = b
	}
	g.stack = append(g.stack, ctx)
}

// pop closes the innermost block: keep-with-next and break-after act
// on the next penalty.
func (g *galley) pop() {
	ctx := g.stack[len(g.stack)-1]
	if noContent(ctx.node) {
		// A block without content produces no box. If it carries an ID, markers
		// or IDs of empty inline elements, a box of height 0 records its
		// position so that references to it are resolved.
		if id, _ := ctx.node.Attr("id"); id != "" || len(ctx.markers) > 0 || len(ctx.ids) > 0 || len(g.pending) > 0 {
			g.box(item{path: g.path(), ord: g.next()}, g.breakBefore(edgeNone))
		}
	}
	g.stack = g.stack[:len(g.stack)-1]
	if ctx.last >= 0 {
		g.finish()
	}
	g.keepNext = g.keepNext.max(keepOf(ctx.node, "keep-with-next"))
	if b := breakValue(ctx.node, "break-after"); b != "" {
		g.brk = b
	}
}

// noContent reports a block without text and without elements except empty
// inline elements and markers. It produces no line.
func noContent(n *tree.Node) bool {
	for _, c := range n.Children {
		switch {
		case c.Kind == tree.Text:
			if strings.TrimSpace(c.Data) != "" {
				return false
			}
		case c.IsFO("marker"):
		case c.IsFO("inline") || c.IsFO("wrapper"):
			if !noContent(c) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// spaceBefore collects space-before of a block. The retained part also
// applies at the start of a page.
func (g *galley) spaceBefore(p *props.Computed) {
	g.spaces = append(g.spaces, spaceSpec{v: p.SpaceBefore, min: p.SpaceBeforeMin, prec: p.SpaceBeforePrec, retain: p.SpaceBeforeRetain})
}

// spaceAfter sammelt space-after eines Blocks.
func (g *galley) spaceAfter(p *props.Computed) {
	g.spaces = append(g.spaces, spaceSpec{v: p.SpaceAfter, min: p.SpaceAfterMin, prec: p.SpaceAfterPrec})
}

// spaceSpec is a space with precedence and conditionality.
type spaceSpec struct {
	v, min areatree.Length
	prec   int
	retain bool
}

// resolveSpaces resolves a sequence of spaces according to XSL 1.1 4.3.1:
// forcing spaces (force) all apply and cancel the others, else the
// highest precedence wins and below that the largest optimum. keep is
// the result at the start of a page, where conditional spaces are dropped.
func resolveSpaces(specs []spaceSpec) (h, min, keep areatree.Length) {
	resolve := func(retainedOnly bool) (areatree.Length, areatree.Length) {
		var forced, forcedMin areatree.Length
		anyForce := false
		bestPrec, found := 0, false
		var best spaceSpec
		for _, s := range specs {
			if retainedOnly && !s.retain {
				continue
			}
			if s.prec == props.PrecForce {
				forced += s.v
				forcedMin += s.min
				anyForce = true
				continue
			}
			if !found || s.prec > bestPrec || s.prec == bestPrec && s.v > best.v {
				bestPrec, best, found = s.prec, s, true
			}
		}
		if anyForce {
			return forced, forcedMin
		}
		return best.v, best.min
	}
	h, min = resolve(false)
	keep, _ = resolve(true)
	return h, min, keep
}

// breakValue reads break-before or break-after. In a region with one column
// column counts like page.
func breakValue(n *tree.Node, prop string) string {
	switch v, _ := n.Attr(prop); v {
	case "page", "column", "odd-page", "even-page":
		return v
	}
	// CSS2 shorthands (XSL 1.1 7.31.16 and 7.31.17).
	short := map[string]string{"break-before": "page-break-before", "break-after": "page-break-after"}[prop]
	switch v, _ := n.Attr(short); v {
	case "always":
		return "page"
	case "left":
		return "even-page"
	case "right":
		return "odd-page"
	}
	return ""
}

// keepInside returns the strongest keep-together binding of the blocks that
// jointly enclose the previous and the new box.
func keepInside(a, b []*blockCtx) keepPair {
	var k keepPair
	for i := 0; i < len(a) && i < len(b) && a[i] == b[i]; i++ {
		k = k.max(a[i].keep)
	}
	return k
}

func newGalley(e *engine, refW areatree.Length, pageNo int) *galley {
	return &galley{e: e, refW: refW, pageNo: pageNo}
}

// contentX returns the content start of a block. start-indent refers
// to the nearest enclosing reference area (XSL 1.1 5.3.2), whose
// content start is refX.
func (g *galley) contentX(p *props.Computed) areatree.Length { return g.refX + p.StartIndent }

// percentBase returns the base width for percentages of a child: the
// content width of the enclosing block, for the reference area itself its
// width.
func (g *galley) percentBase(parent *props.Computed) areatree.Length {
	if parent == g.refProps {
		return g.refW
	}
	return g.contentW(parent)
}
func (g *galley) contentW(p *props.Computed) areatree.Length {
	return max(g.refW-p.StartIndent-p.EndIndent, 0)
}

func (g *galley) path() []*blockCtx {
	return append([]*blockCtx(nil), g.stack...)
}

// box appends a box, preceded by a penalty and the accumulated space.
func (g *galley) box(it item, before int) {
	// A break-after of the last child only takes effect after the bottom edges
	// of the enclosing blocks, their border still belongs on the page.
	if it.edge == edgeBottom && g.brk != "" {
		held := g.brk
		g.brk = ""
		defer func() { g.brk = held }()
	}
	pen := keepBoth(before).max(g.keepNext).max(g.keepPrev).max(keepInside(g.lastPath, it.path))
	if len(g.items) == 0 {
		// Keeps before the first content apply to the enclosing element,
		// such as the row of a table.
		g.leadKeep = max(g.leadKeep, g.keepPrev.page)
	}
	brk := g.brk
	g.keepNext, g.keepPrev, g.brk = keepPair{}, keepPair{}, ""
	if it.ord.less(g.skip) {
		g.spaces = g.spaces[:0]
		return
	}
	if brk != "" {
		pen = keepBoth(penaltyForced)
	}
	if len(g.items) > 0 {
		g.items = append(g.items, item{kind: itPenalty, penalty: pen.page, colPen: pen.col, brk: brk, span: g.span})
	} else if brk != "" {
		// A break before the first content only counts for odd-page and
		// even-page, the page sequence then inserts a blank page before it.
		g.items = append(g.items, item{kind: itPenalty, penalty: penaltyForced, colPen: penaltyForced, brk: brk, span: g.span})
	}
	g.lastPath = it.path
	if h, min, keep := resolveSpaces(g.spaces); h != 0 || keep != 0 {
		g.items = append(g.items, item{kind: itGlue, h: h, shrink: h - min, keep: keep, span: g.span})
	}
	g.spaces = g.spaces[:0]
	it.kind = itBox
	it.seq = len(g.items)
	it.span = g.span
	if len(g.wraps)+len(g.pending) > 0 {
		it.wraps = append(append(it.wraps, g.wraps...), g.pending...)
		g.pending = nil
		for _, w := range it.wraps {
			if w.first < 0 {
				w.first = it.seq
			}
			w.last = it.seq
		}
	}
	for _, ctx := range it.path {
		if ctx.first < 0 {
			ctx.first = it.seq
		}
		ctx.last = it.seq
	}
	g.items = append(g.items, it)
}

// breakBefore returns the penalty before a new box. There is no break
// between the top edge and the first content or before a bottom edge, so
// that borders do not stand alone on a page.
func (g *galley) breakBefore(edge edgeKind) int {
	if edge == edgeBottom {
		return penaltyInf
	}
	for i := len(g.items) - 1; i >= 0; i-- {
		if g.items[i].kind == itBox {
			if g.items[i].edge == edgeTop {
				return penaltyInf
			}
			return 0
		}
	}
	return 0
}

func (g *galley) addLine(l *lineBox, ord ordinal, pen int) {
	g.box(item{h: l.h, path: g.path(), line: l, ord: ord, notes: l.notes}, max(pen, g.breakBefore(edgeNone)))
}

func (g *galley) next() ordinal {
	g.major++
	return ordinal{major: g.major}
}

// blocks generates the entries of the block children of an element.
func (g *galley) blocks(n *tree.Node, p *props.Computed) error {
	for _, ch := range n.Children {
		if ch.Kind != tree.Element || ch.IsFO("marker") {
			continue
		}
		if m, isRetrieve, err := g.retrieve(ch); isRetrieve {
			if err != nil {
				return err
			}
			if m != nil {
				if err := g.mixed(m, p); err != nil {
					return err
				}
			}
			continue
		}
		if g.colW > 0 && !ch.IsFO("wrapper") && tree.Context(ch.Parent).IsFO("flow") {
			g.span = attrOr(ch, "span", "none") == "all"
			g.refW = g.colW
			if g.span {
				g.refW = g.fullW
			}
		}
		if ch.IsFO("wrapper") {
			if err := g.wrapper(ch, p, func(wp *props.Computed) error { return g.blocks(ch, wp) }); err != nil {
				return err
			}
			continue
		}
		n := len(g.items)
		if err := g.block(ch, p); err != nil {
			return err
		}
		if g.span && len(g.items) == n && n > 0 {
			g.items[n-1].balance = true
		}
	}
	return nil
}

// wrapper lays out the content of an fo:wrapper among blocks.
func (g *galley) wrapper(n *tree.Node, p *props.Computed, content func(*props.Computed) error) error {
	wp, err := wrapperProps(p, n)
	if err != nil {
		return err
	}
	if p == g.refProps {
		// The children still are children of the reference area.
		g.refProps = wp
		defer func() { g.refProps = p }()
	}
	w := &wrapCtx{node: n, markers: collectMarkers(n), first: -1, last: -1}
	id, _ := n.Attr("id")
	if id == "" && w.markers == nil {
		return content(wp)
	}
	g.wraps = append(g.wraps, w)
	err = content(wp)
	g.wraps = g.wraps[:len(g.wraps)-1]
	if w.first < 0 {
		g.pending = append(g.pending, w)
	}
	return err
}

// finish assigns wrappers after the last box to it.
func (g *galley) finish() {
	if len(g.pending) == 0 {
		return
	}
	for i := len(g.items) - 1; i >= 0; i-- {
		if it := &g.items[i]; it.kind == itBox {
			for _, w := range g.pending {
				w.first, w.last = it.seq, it.seq
			}
			it.wraps = append(it.wraps, g.pending...)
			g.pending = nil
			return
		}
	}
	g.box(item{path: g.path(), ord: g.next()}, 0)
}

// wrapperProps computes the properties of an element that only passes on
// inherited properties. Margins, borders and spaces have no effect on it.
func wrapperProps(parent *props.Computed, n *tree.Node) (*props.Computed, error) {
	c := *n
	c.Attrs = map[string]string{}
	for a, v := range n.Attrs {
		base, _, _ := strings.Cut(a, "-")
		switch base {
		case "margin", "padding", "border", "space", "background":
			continue
		}
		c.Attrs[a] = v
	}
	return props.Compute(parent, &c, 0)
}

// hasBlocks reports an fo:wrapper that contains block-level elements.
func hasBlocks(n *tree.Node) bool {
	for _, c := range n.Children {
		if c.Kind == tree.Element && isBlockLevel(c) {
			return true
		}
	}
	return false
}

// retrieve resolves fo:retrieve-marker and fo:retrieve-table-marker. The
// second return value reports whether n is such an element.
func (g *galley) retrieve(n *tree.Node) (*tree.Node, bool, error) {
	switch {
	case n.IsFO("retrieve-marker"):
		if g.page == nil {
			return nil, true, tree.Errorf(n, "PDX-FO-328", "fo:retrieve-marker is only allowed in fo:static-content")
		}
		m, err := g.e.retrieveMarker(n, g.page)
		return m, true, err
	case n.IsFO("retrieve-table-marker"):
		if g.tbl == nil {
			return nil, true, tree.Errorf(n, "PDX-FO-329", "fo:retrieve-table-marker is only allowed in fo:table-header and fo:table-footer")
		}
		if g.page == nil {
			// On the first layout the page is not known yet. For the
			// reserved height a marker of the same class from the table applies,
			// the real content follows when drawing.
			cls, _ := n.Attr("retrieve-class-name")
			return g.tbl.sample(cls), true, nil
		}
		m, err := g.tbl.retrieveTableMarker(n, g.page)
		return m, true, err
	}
	return nil, false, nil
}

func (g *galley) block(n *tree.Node, parent *props.Computed) error {
	switch {
	case n.IsFO("table"):
		return g.table(n, parent)
	case n.IsFO("list-block"):
		return g.list(n, parent)
	}
	// Percentages refer to the enclosing block area.
	p, err := props.Compute(parent, n, g.percentBase(parent))
	if err != nil {
		return err
	}
	childParent := p
	if n.IsFO("block-container") {
		if p.Absolute != "" {
			g.box(item{path: g.path(), anchor: &absAnchor{node: n, p: p, page: g.page}, ord: g.next()}, g.breakBefore(edgeNone))
			return nil
		}
		if p.Width != nil {
			// The width fixes the content rectangle, end-indent is
			// adjusted (overconstraint, XSL 1.1 5.3.4). The children inherit the
			// computed value of the property, not the adjustment.
			inherited := *p
			p.EndIndent = max(g.refW-p.StartIndent-*p.Width, 0)
			childParent = &inherited
		}
	}
	ctx := &blockCtx{node: n, p: p}
	ctx.x = g.contentX(p) - p.Padding[areatree.Left]
	ctx.w = g.contentW(p) + p.Padding[areatree.Left] + p.Padding[areatree.Right]
	g.push(ctx)
	g.spaceBefore(p)
	edges := hasBox(p)
	if edges {
		h := p.BorderWidth(areatree.Top) + p.Padding[areatree.Top]
		g.box(item{h: h, path: g.path(), edge: edgeTop, ord: g.next()}, g.breakBefore(edgeTop))
	}

	// An fo:block-container with fixed height is not broken, missing
	// height is filled by a box (block-progression-dimension, XSL 1.1 7.15.3).
	fixedH := n.IsFO("block-container") && p.Height != nil
	if fixedH {
		ctx.keep = keepBoth(penaltyInf)
	}
	// With display-align an empty box before the content takes the space.
	lead := -1
	if fixedH && p.DisplayAlign != "before" {
		g.box(item{path: g.path(), ord: g.next()}, g.breakBefore(edgeNone))
		if n := len(g.items); n > 0 && g.items[n-1].kind == itBox {
			lead = n - 1
		}
	}
	start := len(g.items)
	if n.IsFO("block-container") {
		// fo:block-container is a reference area (XSL 1.1 6.5.3): the
		// indents of the children count from its content rectangle.
		saveX, saveW, saveP := g.refX, g.refW, g.refProps
		g.refX, g.refW, g.refProps = g.contentX(p), g.contentW(p), childParent
		err = g.blocks(n, childParent)
		g.refX, g.refW, g.refProps = saveX, saveW, saveP
	} else {
		err = g.mixed(n, p)
	}
	if err != nil {
		return err
	}
	if fixedH {
		// The space before the first content belongs to the space before the
		// container and does not count toward its height.
		for start < len(g.items) && g.items[start].kind != itBox {
			start++
		}
		var used areatree.Length
		for _, it := range g.items[start:] {
			if it.kind == itBox || it.kind == itGlue {
				used += it.h
			}
		}
		// Too much content first shrinks the spaces down to their minimum
		// (XSL 1.1 4.3).
		if used > *p.Height {
			var shrink areatree.Length
			for _, it := range g.items[start:] {
				if it.kind == itGlue {
					shrink += it.shrink
				}
			}
			if shrink > 0 {
				f := min(1, float64(used-*p.Height)/float64(shrink))
				for i := start; i < len(g.items); i++ {
					it := &g.items[i]
					if it.kind == itGlue && it.shrink > 0 {
						d := areatree.Length(f * float64(it.shrink))
						it.h -= d
						it.shrink -= d
						it.keep = min(it.keep, it.h)
						used -= d
					}
				}
			}
		}
		// Missing height is filled, excess content overflows
		// (7.21.2), the following content starts after the fixed height.
		rest := *p.Height - used
		if lead >= 0 && rest > 0 {
			g.items[lead].h = alignOffset(p.DisplayAlign, rest)
			rest -= g.items[lead].h
		}
		if rest != 0 {
			g.box(item{h: rest, path: g.path(), ord: g.next()}, g.breakBefore(edgeNone))
		}
	}

	if edges {
		// The space after the last child lies inside the padding.
		h := p.Padding[areatree.Bottom] + p.BorderWidth(areatree.Bottom)
		g.box(item{h: h, path: g.path(), edge: edgeBottom, ord: g.next()}, g.breakBefore(edgeBottom))
	}
	g.pop()
	g.spaceAfter(p)
	return nil
}

// alignOffset returns the space before the content per display-align if free
// is the space around it.
func alignOffset(align string, free areatree.Length) areatree.Length {
	switch align {
	case "center":
		return max(free/2, 0)
	case "after":
		return max(free, 0)
	}
	return 0
}

// mixed generates the entries of the mixed content of an fo:block: paragraphs
// of text and inlines, interrupted by child blocks.
func (g *galley) mixed(n *tree.Node, p *props.Computed) error {
	para := newParagraph(g, p, n)
	first := true
	flush := func() error {
		if para.empty() {
			para = newParagraph(g, p, n)
			return nil
		}
		err := g.setParagraph(para, first)
		first = false
		para = newParagraph(g, p, n)
		return err
	}
	var walk func(children []*tree.Node, p *props.Computed) error
	walk = func(children []*tree.Node, p *props.Computed) error {
		for _, ch := range children {
			if ch.IsFO("marker") {
				continue
			}
			if m, isRetrieve, err := g.retrieve(ch); isRetrieve {
				if err != nil {
					return err
				}
				if m != nil {
					if err := walk(m.Children, p); err != nil {
						return err
					}
				}
				continue
			}
			if ch.IsFO("wrapper") && hasBlocks(ch) {
				// The text around the wrapper continues inside it.
				if err := g.wrapper(ch, p, func(wp *props.Computed) error { return walk(ch.Children, wp) }); err != nil {
					return err
				}
				continue
			}
			if ch.Kind == tree.Element && isBlockLevel(ch) {
				if err := flush(); err != nil {
					return err
				}
				if err := g.block(ch, p); err != nil {
					return err
				}
				continue
			}
			if err := para.add(ch, p); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(n.Children, p); err != nil {
		return err
	}
	return flush()
}

// hasBox reports visible borders or padding.
func hasBox(p *props.Computed) bool {
	for i := 0; i < 4; i++ {
		if p.BorderWidth(i) > 0 || p.Padding[i] > 0 {
			return true
		}
	}
	return false
}

func isBlockLevel(n *tree.Node) bool {
	return n.IsFO("block") || n.IsFO("block-container") || n.IsFO("table") || n.IsFO("list-block") ||
		n.IsFO("wrapper") && hasBlocks(n)
}
