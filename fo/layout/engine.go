// Package layout converts an FO tree into an area tree: page masters,
// regions, flow with page breaks, static content, blocks with borders and
// background, line breaking, absolute positioning and images.
//
// The engine works with one cursor per reference area. Blocks are
// opened, their lines placed on the current page and split into fragments
// at a page break. Spaces (space-before, space-after)
// are merged and discarded at the start of a page.
package layout

import (
	"context"
	"strconv"

	"strings"

	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/fo/linebreak"
	"github.com/tim-riep/pdx/fo/props"
	"github.com/tim-riep/pdx/fo/tree"
	"github.com/tim-riep/pdx/font"
	"github.com/tim-riep/pdx/image"
)

// Options controls the layout.
type Options struct {
	// Fonts resolves font families. nil means font.NewRegistry().
	Fonts *font.Registry
	// Resolver loads images and attachments. nil denies every access.
	Resolver Resolver
	// Breaker breaks paragraphs into lines. nil means linebreak.KnuthPlass.
	Breaker linebreak.Breaker
	// Context cancels the layout, checked per pass and per page. nil
	// means no cancellation.
	Context context.Context
	// Warn receives findings that do not prevent typesetting. The same finding
	// can arrive several times.
	Warn func(*tree.Error)
}

type engine struct {
	// rowNums numbers table rows and list items for Tagged PDF,
	// begun remembers blocks of which a fragment has already been placed.
	rowNums map[*rowLayout]int
	begun   map[*blockCtx]bool

	opts       Options
	doc        *areatree.Document
	masters    map[string]*master
	seqMasters map[string]*seqMaster
	fontIDs    map[*font.Face]areatree.FontID
	imgIDs     map[string]areatree.ImageID
	pageNo     int

	// prev holds the texts of page-dependent content from the previous
	// pass, next those of this pass. unstable is set if a reserved
	// width has turned out to be wrong.
	prev, next map[*tree.Node]string
	unstable   bool

	// ids maps each ID to its first and last page (formatted).
	ids map[string]*idPages
	// cited remembers the citations output in this pass.
	cited map[*tree.Node]citation
	// prevIDs are the pages of the IDs from the previous pass.
	prevIDs map[string]*idPages
	// format is the page number format of the current page sequence.
	format string
	// links are internal links and bookmarks for checking at the end.
	links []linkCheck

	// marks are the marker events per page, markOrder in page order.
	marks     map[*areatree.Page]*pageMarks
	markOrder []*pageMarks
	curSeq    *tree.Node
}

// idPages are the first and last page of an ID.
type idPages struct {
	first, last string
}

// citation is an output page citation.
type citation struct {
	ref  string
	last bool
	text string
}

// recordID records that an area with the ID lies on a page.
func (e *engine) recordID(id string, page string) {
	if p, ok := e.ids[id]; ok {
		p.last = page
		return
	}
	e.ids[id] = &idPages{first: page, last: page}
}

// recordDest records the first position of an ID as a jump target.
func (e *engine) recordDest(id string, page *areatree.Page, at areatree.Point, src string) {
	if e.doc.Dests == nil {
		e.doc.Dests = map[string]areatree.Dest{}
	}
	if _, ok := e.doc.Dests[id]; ok {
		return
	}
	for i := len(e.doc.Pages) - 1; i >= 0; i-- {
		if e.doc.Pages[i] == page {
			e.doc.Dests[id] = areatree.Dest{Page: i, At: at, Source: src}
			return
		}
	}
}

// links are the internal links of a pass, checked at the end.
type linkCheck struct {
	node *tree.Node
	id   string
}

// checkLinks checks that internal links and bookmarks point to existing
// IDs.
func (e *engine) checkLinks() error {
	for _, l := range e.links {
		if _, ok := e.doc.Dests[l.id]; !ok {
			return tree.Errorf(l.node, "PDX-FO-301", "internal-destination %q refers to no ID in the document", l.id)
		}
	}
	return nil
}

// citationText returns the text of a citation from the previous pass.
// If it is missing, it is estimated and another pass is needed.
func (e *engine) citationText(n *tree.Node, ref string, last bool) string {
	text := "1"
	if p, ok := e.prevIDs[ref]; ok {
		text = p.first
		if last {
			text = p.last
		}
	}
	e.cited[n] = citation{ref: ref, last: last, text: text}
	return text
}

// checkCitations checks all citations after a pass.
func (e *engine) checkCitations() error {
	for n, c := range e.cited {
		p, ok := e.ids[c.ref]
		if !ok {
			return tree.Errorf(n, "PDX-FO-302", "ref-id %q refers to no ID in the document", c.ref)
		}
		want := p.first
		if c.last {
			want = p.last
		}
		if want != c.text {
			e.unstable = true
		}
	}
	return nil
}

// maxPasses limits the passes for page-dependent content.
const maxPasses = 4

// estimate records the actual text of page-dependent content.
func (e *engine) estimate(n *tree.Node, text string, widthChanged bool) {
	e.next[n] = text
	if widthChanged {
		e.unstable = true
	}
}

// guess returns the text from the previous pass or an estimate.
func (e *engine) guess(n *tree.Node) string {
	if t, ok := e.prev[n]; ok {
		return t
	}
	return "1"
}

// Layout lays out the document.
func Layout(root *tree.Node, opts Options) (*areatree.Document, error) {
	if opts.Fonts == nil {
		opts.Fonts = font.NewRegistry()
	}
	if opts.Breaker == nil {
		opts.Breaker = linebreak.KnuthPlass{}
	}
	if opts.Resolver == nil {
		opts.Resolver = denyResolver{}
	}
	if opts.Context == nil {
		opts.Context = context.Background()
	}
	if err := checkIDs(root); err != nil {
		return nil, err
	}
	prev := map[*tree.Node]string{}
	prevIDs := map[string]*idPages{}
	for pass := 1; ; pass++ {
		if err := opts.Context.Err(); err != nil {
			return nil, err
		}
		e := &engine{
			opts:       opts,
			doc:        &areatree.Document{},
			masters:    map[string]*master{},
			seqMasters: map[string]*seqMaster{},
			ids:        map[string]*idPages{},
			cited:      map[*tree.Node]citation{},
			marks:      map[*areatree.Page]*pageMarks{},
			fontIDs:    map[*font.Face]areatree.FontID{},
			imgIDs:     map[string]areatree.ImageID{},
			prev:       prev,
			prevIDs:    prevIDs,
			next:       map[*tree.Node]string{},
		}
		if err := e.run(root); err != nil {
			return nil, err
		}
		if err := e.checkCitations(); err != nil {
			return nil, err
		}
		if err := e.checkLinks(); err != nil {
			return nil, err
		}
		if !e.unstable {
			return e.doc, nil
		}
		if pass == maxPasses {
			return nil, tree.Errorf(root, "PDX-FO-303", "page numbers not stable after %d passes", maxPasses)
		}
		prev, prevIDs = e.next, e.ids
	}
}

// checkIDs checks that each ID occurs only once.
func checkIDs(root *tree.Node) error {
	seen := map[string]*tree.Node{}
	var walk func(n *tree.Node) error
	walk = func(n *tree.Node) error {
		if n.Kind != tree.Element {
			return nil
		}
		if id, ok := n.Attr("id"); ok && id != "" && n.Space == tree.NSFO {
			if prev, dup := seen[id]; dup {
				return tree.Errorf(n, "PDX-FO-304", "id %q is a duplicate, first at %s", id, prev.Pos())
			}
			seen[id] = n
		}
		for _, c := range n.Children {
			if err := walk(c); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(root)
}

func (e *engine) run(root *tree.Node) error {
	rootProps, err := props.Compute(props.Root(), root, 0)
	if err != nil {
		return err
	}
	e.doc.Meta.Lang = rootProps.Lang
	sequences := 0
	for _, c := range root.Children {
		switch {
		case c.IsFO("layout-master-set"):
			if err := e.readMasters(c); err != nil {
				return err
			}
		case c.IsFO("bookmark-tree"):
			bms, err := e.bookmarks(c)
			if err != nil {
				return err
			}
			e.doc.Bookmarks = bms
		case c.IsFO("declarations"):
			if err := e.declarations(c); err != nil {
				return err
			}
		case c.IsFO("page-sequence"):
			if len(e.masters) == 0 {
				return tree.Errorf(c, "PDX-FO-305", "fo:layout-master-set is missing before fo:page-sequence")
			}
			sequences++
			if err := e.pageSequence(c, rootProps); err != nil {
				return err
			}
		}
	}
	if sequences == 0 {
		return tree.Errorf(root, "PDX-FO-306", "fo:root contains no fo:page-sequence")
	}
	return nil
}

// master is a simple page master.
type master struct {
	node          *tree.Node
	width, height areatree.Length
	body          areatree.Rect
	bodyName      string
	bodyNode      *tree.Node
	// cols is the number of columns of width colW with distance gap.
	cols      int
	colW, gap areatree.Length
	// align is display-align of the region body.
	align   string
	bg      *areatree.Color
	regions []*region // the four outer regions
}

type region struct {
	node  *tree.Node
	name  string
	rect  areatree.Rect
	align string
	bg    *areatree.Color
}

func (e *engine) readMasters(lms *tree.Node) error {
	for _, m := range lms.Children {
		if m.IsFO("page-sequence-master") {
			if err := e.readSequenceMaster(m); err != nil {
				return err
			}
			continue
		}
		if !m.IsFO("simple-page-master") {
			continue
		}
		name, ok := m.Attr("master-name")
		if !ok || name == "" {
			return tree.Errorf(m, "PDX-FO-307", "master-name is missing")
		}
		if _, dup := e.masters[name]; dup || e.seqMasters[name] != nil {
			return tree.Errorf(m, "PDX-FO-308", "master-name %q is a duplicate", name)
		}
		w, err := props.LengthAttr(m, "page-width", areatree.Points(595.276), 12*areatree.Pt, -1)
		if err != nil {
			return err
		}
		h, err := props.LengthAttr(m, "page-height", areatree.Points(841.89), 12*areatree.Pt, -1)
		if err != nil {
			return err
		}
		if w <= 0 || h <= 0 || w > 14400*areatree.Pt || h > 14400*areatree.Pt {
			return tree.Errorf(m, "PDX-FO-309", "page size %sx%s pt is invalid", w, h)
		}
		margins, err := props.Margins(m, w)
		if err != nil {
			return err
		}
		content := areatree.Rect{X: margins[areatree.Left], Y: margins[areatree.Top],
			W: w - margins[areatree.Left] - margins[areatree.Right], H: h - margins[areatree.Top] - margins[areatree.Bottom]}
		mm := &master{node: m, width: w, height: h}
		for _, r := range m.Children {
			switch {
			case r.IsFO("region-body"):
				bm, err := props.Margins(r, content.W)
				if err != nil {
					return err
				}
				mm.body = areatree.Rect{X: content.X + bm[areatree.Left], Y: content.Y + bm[areatree.Top],
					W: content.W - bm[areatree.Left] - bm[areatree.Right], H: content.H - bm[areatree.Top] - bm[areatree.Bottom]}
				mm.bodyName = attrOr(r, "region-name", "xsl-region-body")
				mm.bodyNode = r
				rp, err := props.Compute(props.Root(), r, content.W)
				if err != nil {
					return err
				}
				mm.align, mm.bg = rp.DisplayAlign, rp.Background
				if err := mm.columns(r); err != nil {
					return err
				}
			case r.IsFO("region-before"), r.IsFO("region-after"), r.IsFO("region-start"), r.IsFO("region-end"):
				side := r.IsFO("region-start") || r.IsFO("region-end")
				base := content.H
				if side {
					base = content.W
				}
				ext, err := props.LengthAttr(r, "extent", 0, 12*areatree.Pt, base)
				if err != nil {
					return err
				}
				reg := &region{node: r, name: attrOr(r, "region-name", "xsl-"+r.Name)}
				rp, err := props.Compute(props.Root(), r, content.W)
				if err != nil {
					return err
				}
				reg.align, reg.bg = rp.DisplayAlign, rp.Background
				reg.rect = content
				switch r.Name {
				case "region-before":
					reg.rect.H = ext
				case "region-after":
					reg.rect.Y, reg.rect.H = content.Y+content.H-ext, ext
				case "region-start":
					reg.rect.W = ext
				case "region-end":
					reg.rect.X, reg.rect.W = content.X+content.W-ext, ext
				}
				mm.regions = append(mm.regions, reg)
			}
		}
		mm.precedence()
		if mm.bodyNode == nil {
			return tree.Errorf(m, "PDX-FO-310", "fo:region-body is missing")
		}
		// A region of size 0 is allowed, content does not fit there and
		// flows to the next page. Negative sizes are an error.
		if mm.body.W < 0 || mm.body.H < 0 {
			return tree.Errorf(mm.bodyNode, "PDX-FO-311", "fo:region-body has a negative size, the margins are too large")
		}
		e.masters[name] = mm
	}
	return e.checkMasters()
}

// columns reads column-count and column-gap of the region body.
func (m *master) columns(r *tree.Node) error {
	m.cols, m.colW = 1, m.body.W
	v := strings.TrimSpace(attrOr(r, "column-count", "1"))
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 100 {
		return tree.Errorf(r, "PDX-FO-393", "column-count %q is invalid", v)
	}
	if n == 1 {
		return nil
	}
	gap, err := props.LengthAttr(r, "column-gap", 12*areatree.Pt, 12*areatree.Pt, m.body.W)
	if err != nil {
		return err
	}
	m.cols, m.gap = n, gap
	m.colW = (m.body.W - areatree.Length(n-1)*gap) / areatree.Length(n)
	if m.colW <= 0 || gap < 0 {
		return tree.Errorf(r, "PDX-FO-394", "%d columns with a gap of %s pt do not fit into the region body", n, gap)
	}
	return nil
}

// precedence resolves the corners (XSL 1.1 7.27.17): region-before and
// region-after with precedence="true" take the full width, otherwise the
// regions at the sides take the full height.
func (m *master) precedence() {
	find := func(name string) *region {
		for _, r := range m.regions {
			if r.node.IsFO(name) {
				return r
			}
		}
		return nil
	}
	sides := []*region{find("region-start"), find("region-end")}
	for i, r := range []*region{find("region-before"), find("region-after")} {
		if r == nil {
			continue
		}
		wins := attrOr(r.node, "precedence", "false") == "true"
		for k, s := range sides {
			switch {
			case s == nil:
			case wins:
				s.rect.H -= r.rect.H
				if i == 0 {
					s.rect.Y += r.rect.H
				}
			default:
				r.rect.W -= s.rect.W
				if k == 0 {
					r.rect.X += s.rect.W
				}
			}
		}
	}
}

func attrOr(n *tree.Node, name, def string) string {
	if v, ok := n.Attr(name); ok && v != "" {
		return v
	}
	return def
}

// fontID registers a font in the document.
func (e *engine) fontID(f *font.Face) areatree.FontID {
	if id, ok := e.fontIDs[f]; ok {
		return id
	}
	id := areatree.FontID(len(e.doc.Fonts))
	e.doc.Fonts = append(e.doc.Fonts, areatree.FontRef{Source: f})
	e.fontIDs[f] = id
	return id
}

// imageID loads an image via the resolver and registers it once.
func (e *engine) imageID(n *tree.Node, src string) (areatree.ImageID, *image.Image, error) {
	data, err := e.opts.Resolver.Read(src)
	if err != nil {
		return 0, nil, tree.Errorf(n, "PDX-FO-312", "image %q: %v", src, err)
	}
	im, err := image.Load(data)
	if err != nil {
		return 0, nil, tree.Errorf(n, "PDX-FO-312", "image %q: %v", src, err)
	}
	id, im := e.addImage(im)
	e.warnVector(n, src, im)
	return id, im, nil
}

// warnVector reports the content of a drawing that is not shown.
func (e *engine) warnVector(n *tree.Node, src string, im *image.Image) {
	if im.Vector != nil && len(im.Vector.Unsupported) > 0 && e.opts.Warn != nil {
		e.opts.Warn(tree.Errorf(n, "PDX-FO-405", "drawing %q is incomplete, not supported: %s", src, strings.Join(im.Vector.Unsupported, ", ")).(*tree.Error))
	}
}

// addImage adds an image to the document once.
func (e *engine) addImage(im *image.Image) (areatree.ImageID, *image.Image) {
	if id, ok := e.imgIDs[im.Key()]; ok {
		return id, e.doc.Images[id].Source.(*image.Image)
	}
	id := areatree.ImageID(len(e.doc.Images))
	e.doc.Images = append(e.doc.Images, areatree.ImageRef{Source: im})
	e.imgIDs[im.Key()] = id
	return id, im
}

func (e *engine) face(n *tree.Node, p *props.Computed) (*font.Face, error) {
	f, err := e.opts.Fonts.Lookup(p.FontFamily, p.FontWeight, p.Italic)
	if err != nil {
		return nil, tree.Errorf(n, "PDX-FO-313", "%v", err)
	}
	return f, nil
}

// bookmarks reads fo:bookmark-tree (XSL 1.1 6.11).
func (e *engine) bookmarks(n *tree.Node) ([]areatree.Bookmark, error) {
	var out []areatree.Bookmark
	for _, c := range n.Children {
		if !c.IsFO("bookmark") {
			continue
		}
		bm := areatree.Bookmark{Open: attrOr(c, "starting-state", "show") == "show"}
		if id, ok := c.Attr("internal-destination"); ok && id != "" {
			bm.Dest = id
			e.links = append(e.links, linkCheck{node: c, id: id})
		} else if u, ok := c.Attr("external-destination"); ok && u != "" {
			bm.URI = srcURI(u)
		} else {
			return nil, tree.Errorf(c, "PDX-FO-314", "fo:bookmark without internal-destination or external-destination")
		}
		for _, t := range c.Children {
			if t.IsFO("bookmark-title") {
				var b strings.Builder
				for _, x := range t.Children {
					if x.Kind == tree.Text {
						b.WriteString(x.Data)
					}
				}
				bm.Title = strings.Join(strings.Fields(b.String()), " ")
			}
		}
		kids, err := e.bookmarks(c)
		if err != nil {
			return nil, err
		}
		bm.Children = kids
		out = append(out, bm)
	}
	return out, nil
}
