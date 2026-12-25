package svg

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/tim-riep/pdx/internal/csscolor"
	"github.com/tim-riep/pdx/msg"
)

type parser struct {
	d      *Drawing
	ids    map[string]*elem
	rules  []rule
	seen   map[string]bool
	shapes int
	points int
}

// note records content without effect, each finding once.
func (p *parser) note(s string) {
	if len(s) > 80 {
		s = s[:80] + "…"
	}
	if !p.seen[s] {
		p.seen[s] = true
		p.d.Unsupported = append(p.d.Unsupported, s)
	}
}

func tooLarge() error {
	return msg.Errorf("PDX-SVG-107", "SVG: the drawing has more than %d elements or %d points", maxShapes, maxPoints)
}

func (p *parser) index(e *elem) {
	if id := e.attr("id"); id != "" && p.ids[id] == nil {
		p.ids[id] = e
	}
	if e.name == "style" {
		p.readCSS(e.text)
	}
	for _, c := range e.children {
		p.index(c)
	}
}

// state holds the inherited properties.
type state struct {
	fill, stroke               string
	fillOpacity, strokeOpacity float64
	evenOdd, clipEvenOdd       bool
	width, miter, phase        float64
	cap, join                  int
	dash                       []float64
	color                      Color
	hidden                     bool
	em                         float64
	vw, vh                     float64 // viewport for percentages
	// The following are not inherited.
	opacity   float64
	clip      string
	transform Matrix
	none      bool
}

func initial() state {
	return state{fill: "black", stroke: "none", fillOpacity: 1, strokeOpacity: 1, width: 1, miter: 4, em: 16, opacity: 1, transform: Identity}
}

// diag is the reference of percentages that are neither horizontal nor
// vertical (SVG 1.1 7.10).
func (s *state) diag() float64 { return math.Sqrt((s.vw*s.vw + s.vh*s.vh) / 2) }

func opacity(v string) (float64, bool) {
	sc := scanner{s: v}
	f, ok := sc.number()
	if !ok {
		return 1, false
	}
	if strings.TrimSpace(sc.s[sc.i:]) == "%" {
		f /= 100
	}
	return math.Min(math.Max(f, 0), 1), true
}

// style applies the properties of an element to the inherited state.
func (p *parser) style(e *elem, st state) (state, error) {
	st.opacity, st.clip, st.transform, st.none = 1, "", Identity, false
	props := p.properties(e)
	bad := func(name string) { p.note("invalid value " + strconv.Quote(props[name]) + " of " + name) }
	if v, ok := props["color"]; ok && v != "inherit" {
		if c, _, ok := parseColor(v, st.color); ok {
			st.color = c
		}
	}
	if v, ok := props["font-size"]; ok {
		if l, ok := length(v, st.em, st.em); ok {
			st.em = l
		}
	}
	names := make([]string, 0, len(props))
	for name := range props {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		v := props[name]
		if v == "inherit" {
			continue
		}
		num := func(dst *float64, ref float64) {
			if l, ok := length(v, ref, st.em); ok && l >= 0 {
				*dst = l
			} else {
				bad(name)
			}
		}
		switch name {
		case "fill":
			st.fill = v
		case "stroke":
			st.stroke = v
		case "fill-opacity":
			st.fillOpacity, _ = opacity(v)
		case "stroke-opacity":
			st.strokeOpacity, _ = opacity(v)
		case "opacity":
			st.opacity, _ = opacity(v)
		case "fill-rule":
			st.evenOdd = v == "evenodd"
		case "clip-rule":
			st.clipEvenOdd = v == "evenodd"
		case "stroke-width":
			num(&st.width, st.diag())
		case "stroke-miterlimit":
			num(&st.miter, 1)
		case "stroke-dashoffset":
			if l, ok := length(v, st.diag(), st.em); ok {
				st.phase = l
			}
		case "stroke-linecap":
			st.cap = map[string]int{"round": 1, "square": 2}[v]
		case "stroke-linejoin":
			st.join = map[string]int{"round": 1, "bevel": 2}[v]
		case "stroke-dasharray":
			st.dash = nil
			if v == "none" {
				break
			}
			sum := 0.0
			for _, f := range strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune(", \t\r\n", r) }) {
				l, ok := length(f, st.diag(), st.em)
				if !ok || l < 0 {
					bad(name)
					sum = 0
					break
				}
				st.dash = append(st.dash, l)
				sum += l
			}
			if sum == 0 {
				st.dash = nil
			} else if len(st.dash)%2 == 1 {
				st.dash = append(st.dash, st.dash...)
			}
		case "display":
			st.none = v == "none"
		case "visibility":
			st.hidden = v == "hidden" || v == "collapse"
		case "clip-path":
			if v != "none" {
				st.clip = v
			}
		case "transform":
			m, ok := parseTransform(v)
			if !ok {
				if v != "none" && v != "" {
					bad(name)
				}
				m = Identity
			}
			st.transform = m
		case "mask", "filter", "marker", "marker-start", "marker-mid", "marker-end":
			if v != "none" && v != "" {
				p.note(name)
			}
		case "mix-blend-mode":
			if v != "normal" {
				p.note(name)
			}
		case "vector-effect":
			if v != "none" {
				p.note(name)
			}
		}
	}
	if len(st.dash) > 64 {
		return st, msg.New("PDX-SVG-105", "SVG: stroke-dasharray has too many values")
	}
	return st, nil
}

// children reads the content of a container.
func (p *parser) children(e *elem, st state, m Matrix, depth int) ([]Item, error) {
	if depth > maxDepth {
		return nil, msg.New("PDX-SVG-102", "SVG: the elements are nested too deeply")
	}
	var out []Item
	for _, c := range e.children {
		// No language is chosen and no extension is supported, the general
		// alternative without conditions applies.
		if e.name == "switch" && (hasAttr(c, "systemLanguage") || c.attr("requiredExtensions") != "") {
			continue
		}
		items, err := p.element(c, st, m, depth)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
		if e.name == "switch" && len(items) > 0 {
			break
		}
	}
	return out, nil
}

func (p *parser) element(e *elem, parent state, m Matrix, depth int) ([]Item, error) {
	switch e.name {
	case foreign, "defs", "title", "desc", "metadata", "style", "symbol", "clipPath", "linearGradient", "radialGradient", "script",
		"view", "cursor", "font", "font-face", "marker", "mask", "filter", "pattern":
		if e.name == "script" {
			p.note("script")
		}
		return nil, nil
	}
	// Every element counts, also empty ones: nested use multiplies them.
	if p.shapes++; p.shapes > maxShapes {
		return nil, tooLarge()
	}
	st, err := p.style(e, parent)
	if err != nil || st.none {
		return nil, err
	}
	m = m.Mul(st.transform)
	var items []Item
	switch e.name {
	case "g", "a", "switch":
		items, err = p.children(e, st, m, depth+1)
	case "svg":
		items, err = p.viewport(e, st, m, depth, e.attr("width"), e.attr("height"), true)
	case "use":
		items, err = p.use(e, st, m, depth)
	case "path", "rect", "circle", "ellipse", "line", "polyline", "polygon":
		items, err = p.shape(e, st, m)
	default:
		p.note("element " + e.name)
		return nil, nil
	}
	if err != nil || len(items) == 0 {
		return nil, err
	}
	var clips []Clip
	if st.clip != "" {
		box := itemsBox(e, st, p)
		clips, err = p.clip(st.clip, st, m, box, 0)
		if err != nil {
			return nil, err
		}
	}
	if st.opacity == 0 {
		return nil, nil
	}
	if st.opacity < 1 || clips != nil {
		return []Item{&Group{Opacity: st.opacity, Clip: clips, Items: items}}, nil
	}
	return items, nil
}

// viewport reads the content of an inner svg element or a symbol.
func (p *parser) viewport(e *elem, st state, m Matrix, depth int, ws, hs string, place bool) ([]Item, error) {
	w, h := st.vw, st.vh
	if l, ok := length(ws, st.vw, st.em); ok {
		w = l
	}
	if l, ok := length(hs, st.vh, st.em); ok {
		h = l
	}
	if w <= 0 || h <= 0 {
		return nil, nil
	}
	if place {
		x, _ := length(e.attr("x"), st.vw, st.em)
		y, _ := length(e.attr("y"), st.vh, st.em)
		m = m.Mul(Matrix{1, 0, 0, 1, x, y})
	}
	frame := rect(0, 0, w, h, 0, 0).transform(m)
	st.vw, st.vh = w, h
	if bx, by, bw, bh, ok := viewBox(e); ok {
		m = m.Mul(fit(bx, by, bw, bh, 0, 0, w, h, e.attr("preserveAspectRatio")))
		st.vw, st.vh = bw, bh
	}
	items, err := p.children(e, st, m, depth+1)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	if p.properties(e)["overflow"] == "visible" || e.attr("overflow") == "visible" {
		return items, nil
	}
	return []Item{&Group{Opacity: 1, Clip: []Clip{{Path: frame}}, Items: items}}, nil
}

func (p *parser) use(e *elem, st state, m Matrix, depth int) ([]Item, error) {
	href := e.attr("href")
	if !strings.HasPrefix(href, "#") {
		p.note("reference " + strconv.Quote(href) + " to another file")
		return nil, nil
	}
	t := p.ids[href[1:]]
	if t == nil {
		p.note("reference " + strconv.Quote(href) + " without target")
		return nil, nil
	}
	for a := e; a != nil; a = a.parent {
		if a == t {
			return nil, msg.Errorf("PDX-SVG-106", "SVG: the element %q contains itself through use", href[1:])
		}
	}
	if depth >= maxDepth {
		return nil, msg.New("PDX-SVG-102", "SVG: the elements are nested too deeply")
	}
	x, _ := length(e.attr("x"), st.vw, st.em)
	y, _ := length(e.attr("y"), st.vh, st.em)
	m = m.Mul(Matrix{1, 0, 0, 1, x, y})
	if t.name == "symbol" {
		ts, err := p.style(t, st)
		if err != nil {
			return nil, err
		}
		return p.viewport(t, ts, m, depth+1, e.attr("width"), e.attr("height"), false)
	}
	return p.element(t, st, m, depth+1)
}

// outline returns the path of a shape element in its own coordinates.
func (p *parser) outline(e *elem, st *state) Path {
	num := func(name string, ref float64) float64 {
		v, _ := length(e.attr(name), ref, st.em)
		return v
	}
	x, y, d := st.vw, st.vh, st.diag()
	switch e.name {
	case "path":
		path, ok := parsePath(e.attrs["d"])
		if !ok {
			p.note("invalid path data")
		}
		return path
	case "rect":
		w, h := num("width", x), num("height", y)
		if w <= 0 || h <= 0 {
			return Path{}
		}
		rx, okx := length(e.attr("rx"), x, st.em)
		ry, oky := length(e.attr("ry"), y, st.em)
		if !okx {
			rx = ry
		}
		if !oky {
			ry = rx
		}
		return rect(num("x", x), num("y", y), w, h, rx, ry)
	case "circle":
		if r := num("r", d); r > 0 {
			return ellipse(num("cx", x), num("cy", y), r, r)
		}
	case "ellipse":
		if rx, ry := num("rx", x), num("ry", y); rx > 0 && ry > 0 {
			return ellipse(num("cx", x), num("cy", y), rx, ry)
		}
	case "line":
		var l Path
		l.move(Point{num("x1", x), num("y1", y)})
		l.line(Point{num("x2", x), num("y2", y)})
		return l
	case "polyline", "polygon":
		var l Path
		v := numbers(e.attr("points"))
		for i := 0; i+1 < len(v); i += 2 {
			if q := (Point{v[i], v[i+1]}); i == 0 {
				l.move(q)
			} else {
				l.line(q)
			}
		}
		if e.name == "polygon" && len(l.Ops) > 0 {
			l.close()
		}
		return l
	}
	return Path{}
}

func (p *parser) shape(e *elem, st state, m Matrix) ([]Item, error) {
	if st.hidden {
		return nil, nil
	}
	path := p.outline(e, &st)
	if len(path.Ops) < 2 {
		return nil, nil
	}
	p.points += len(path.Pts)
	if p.points > maxPoints {
		return nil, tooLarge()
	}
	s := &Shape{Path: path.transform(m), EvenOdd: st.evenOdd, FillOpacity: st.fillOpacity}
	var a float64
	if e.name != "line" {
		s.Fill, a = p.paint(st.fill, &st, path, m)
		s.FillOpacity *= a
	}
	if s.FillOpacity == 0 {
		s.Fill = nil
	}
	if st.width > 0 && st.strokeOpacity > 0 && math.Abs(m.Det()) > 1e-18 {
		if pt, a := p.paint(st.stroke, &st, path, m); pt != nil && a > 0 {
			s.Stroke = &Stroke{Paint: pt, Opacity: st.strokeOpacity * a, Width: st.width, Cap: st.cap, Join: st.join,
				Miter: math.Max(st.miter, 1), Dash: st.dash, Phase: st.phase, Matrix: m}
		}
	}
	if s.Fill == nil && s.Stroke == nil {
		return nil, nil
	}
	return []Item{s}, nil
}

// paint resolves fill or stroke to a paint and the opacity from its color.
func (p *parser) paint(v string, st *state, path Path, m Matrix) (Paint, float64) {
	if strings.HasPrefix(v, "url(") {
		ref, rest, _ := strings.Cut(v[4:], ")")
		ref = strings.Trim(strings.TrimSpace(ref), `"'`)
		t := p.ids[strings.TrimPrefix(ref, "#")]
		if t != nil && strings.HasPrefix(ref, "#") && (t.name == "linearGradient" || t.name == "radialGradient") {
			return p.gradient(t, st, path, m)
		}
		if t != nil {
			p.note("fill with " + t.name)
		} else {
			p.note("fill with a reference " + strconv.Quote(ref) + " without target")
		}
		if v = strings.TrimSpace(rest); v == "" {
			return nil, 0
		}
	}
	if v == "none" || v == "" {
		return nil, 0
	}
	c, a, ok := parseColor(v, st.color)
	if !ok {
		p.note("color " + strconv.Quote(v))
		return Color{}, 1
	}
	return c, a
}

// parseColor reads a color with its opacity.
func parseColor(v string, current Color) (Color, float64, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "currentcolor":
		return current, 1, true
	case "transparent":
		return Color{}, 0, true
	}
	if n, ok := csscolor.Named[v]; ok {
		return rgb(n), 1, true
	}
	if h, ok := strings.CutPrefix(v, "#"); ok {
		if len(h) == 3 || len(h) == 4 {
			var b strings.Builder
			for _, c := range h {
				b.WriteRune(c)
				b.WriteRune(c)
			}
			h = b.String()
		}
		n, err := strconv.ParseUint(h, 16, 32)
		switch {
		case err != nil:
		case len(h) == 6:
			return rgb(uint32(n)), 1, true
		case len(h) == 8:
			return rgb(uint32(n >> 8)), float64(n&0xff) / 255, true
		}
		return Color{}, 1, false
	}
	name, args, ok := strings.Cut(v, "(")
	args, _, closed := strings.Cut(args, ")")
	if !ok || !closed {
		return Color{}, 1, false
	}
	f := strings.FieldsFunc(args, func(r rune) bool { return strings.ContainsRune(", \t/", r) })
	if len(f) != 3 && len(f) != 4 {
		return Color{}, 1, false
	}
	a := 1.0
	if len(f) == 4 {
		if a, ok = opacity(f[3]); !ok {
			return Color{}, 1, false
		}
	}
	var c Color
	for i := range c {
		pct := strings.HasSuffix(f[i], "%")
		n, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSuffix(f[i], "%"), "deg"), 64)
		if err != nil {
			return Color{}, 1, false
		}
		if pct {
			c[i] = n / 100
		} else {
			c[i] = n / 255
		}
	}
	switch name {
	case "rgb", "rgba":
	case "hsl", "hsla":
		c = hsl(c[0]*255, clamp(c[1]), clamp(c[2]))
	default:
		return Color{}, 1, false
	}
	for i := range c {
		c[i] = clamp(c[i])
	}
	return c, a, true
}

func clamp(v float64) float64 { return math.Min(math.Max(v, 0), 1) }

func rgb(n uint32) Color {
	return Color{float64(n>>16&0xff) / 255, float64(n>>8&0xff) / 255, float64(n&0xff) / 255}
}

func hsl(h, s, l float64) Color {
	h = math.Mod(math.Mod(h, 360)+360, 360) / 30
	a := s * math.Min(l, 1-l)
	f := func(n float64) float64 {
		k := math.Mod(n+h, 12)
		return l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1))
	}
	return Color{f(0), f(8), f(4)}
}

// gradient resolves a gradient for the shape path. The opacity of the stops
// has no counterpart in a PDF shading, their mean applies.
func (p *parser) gradient(e *elem, st *state, path Path, m Matrix) (Paint, float64) {
	attrs := map[string]string{}
	var stops []*elem
	seen := map[*elem]bool{}
	for g := e; g != nil && !seen[g]; {
		seen[g] = true
		for k, v := range g.attrs {
			if _, ok := attrs[k]; !ok {
				attrs[k] = v
			}
		}
		if stops == nil {
			for _, c := range g.children {
				if c.name == "stop" {
					stops = append(stops, c)
				}
			}
		}
		href := g.attr("href")
		if !strings.HasPrefix(href, "#") {
			break
		}
		g = p.ids[href[1:]]
	}
	out := &Gradient{Radial: e.name == "radialGradient"}
	alpha, first := 0.0, -1.0
	for _, s := range stops {
		props := p.properties(s)
		off, _ := opacity(s.attr("offset"))
		if n := len(out.Stops); n > 0 {
			off = math.Max(off, out.Stops[n-1].Offset)
		}
		c, a := Color{}, 1.0
		if v, ok := props["stop-color"]; ok {
			var good bool
			if c, a, good = parseColor(v, st.color); !good {
				p.note("color " + strconv.Quote(v))
			}
		}
		if v, ok := props["stop-opacity"]; ok {
			o, _ := opacity(v)
			a *= o
		}
		if first < 0 {
			first = a
		} else if a != first {
			p.note("gradient with varying stop-opacity")
		}
		alpha += a
		out.Stops = append(out.Stops, Stop{off, c})
	}
	if len(out.Stops) == 0 {
		return nil, 0
	}
	alpha /= float64(len(out.Stops))
	lastColor := out.Stops[len(out.Stops)-1].Color
	if len(out.Stops) == 1 {
		return lastColor, alpha
	}
	if v := attrs["spreadMethod"]; v != "" && v != "pad" {
		p.note("spreadMethod " + v)
	}
	box := attrs["gradientUnits"] != "userSpaceOnUse"
	rx, ry, rd := st.vw, st.vh, st.diag()
	if box {
		x0, y0, x1, y1, ok := path.bounds()
		if !ok || x1-x0 == 0 || y1-y0 == 0 {
			return lastColor, alpha // SVG 1.1 7.11
		}
		m = m.Mul(Matrix{x1 - x0, 0, 0, y1 - y0, x0, y0})
		rx, ry, rd = 1, 1, 1
	}
	num := func(name, def string, ref float64) float64 {
		v, ok := attrs[name]
		if !ok {
			v = def
		}
		f, _ := length(v, ref, st.em)
		return f
	}
	if t := attrs["gradientTransform"]; t != "" {
		g, ok := parseTransform(t)
		if !ok {
			p.note("invalid value of gradientTransform")
		} else {
			m = m.Mul(g)
		}
	}
	out.Matrix = m
	if !out.Radial {
		out.X1, out.Y1 = num("x1", "0%", rx), num("y1", "0%", ry)
		out.X2, out.Y2 = num("x2", "100%", rx), num("y2", "0%", ry)
		if out.X1 == out.X2 && out.Y1 == out.Y2 || m.Det() == 0 {
			return lastColor, alpha
		}
		return out, alpha
	}
	out.X2, out.Y2, out.R = num("cx", "50%", rx), num("cy", "50%", ry), num("r", "50%", rd)
	if out.R <= 0 || m.Det() == 0 {
		return lastColor, alpha
	}
	out.X1, out.Y1 = out.X2, out.Y2
	if _, ok := attrs["fx"]; ok {
		out.X1 = num("fx", "", rx)
	}
	if _, ok := attrs["fy"]; ok {
		out.Y1 = num("fy", "", ry)
	}
	// The focus must lie inside the circle.
	if d := math.Hypot(out.X1-out.X2, out.Y1-out.Y2); d > 0.99*out.R {
		f := 0.99 * out.R / d
		out.X1, out.Y1 = out.X2+(out.X1-out.X2)*f, out.Y2+(out.Y1-out.Y2)*f
	}
	return out, alpha
}

// itemsBox returns the extent of an element for objectBoundingBox. Only
// single shapes have one here.
func itemsBox(e *elem, st state, p *parser) Path { return p.outline(e, &st) }

// clip resolves a clipping path. m is the coordinate system of the clipped
// element.
func (p *parser) clip(v string, st state, m Matrix, box Path, depth int) ([]Clip, error) {
	ref, _, _ := strings.Cut(strings.TrimPrefix(v, "url("), ")")
	ref = strings.Trim(strings.TrimSpace(ref), `"'`)
	e := p.ids[strings.TrimPrefix(ref, "#")]
	if !strings.HasPrefix(v, "url(") || e == nil || e.name != "clipPath" || depth > 8 {
		p.note("clip-path " + v)
		return nil, nil
	}
	if e.attr("clipPathUnits") == "objectBoundingBox" {
		x0, y0, x1, y1, ok := box.bounds()
		if !ok {
			p.note("clipPathUnits objectBoundingBox on a group")
			return nil, nil
		}
		m = m.Mul(Matrix{x1 - x0, 0, 0, y1 - y0, x0, y0})
	}
	base := initial()
	base.vw, base.vh, base.em = st.vw, st.vh, st.em
	cs, err := p.style(e, base)
	if err != nil {
		return nil, err
	}
	m = m.Mul(cs.transform)
	out := Clip{}
	n := 0
	for _, c := range e.children {
		s, err := p.style(c, cs)
		if err != nil {
			return nil, err
		}
		if s.none || s.hidden {
			continue
		}
		cm := m.Mul(s.transform)
		t := c
		if c.name == "use" {
			x, _ := length(c.attr("x"), s.vw, s.em)
			y, _ := length(c.attr("y"), s.vh, s.em)
			t = p.ids[strings.TrimPrefix(c.attr("href"), "#")]
			if t == nil {
				continue
			}
			if s, err = p.style(t, s); err != nil {
				return nil, err
			}
			cm = cm.Mul(Matrix{1, 0, 0, 1, x, y}).Mul(s.transform)
		}
		path := p.outline(t, &s)
		if len(path.Ops) == 0 {
			if t.name != foreign && t.name != "title" && t.name != "desc" && t.name != "path" && t.name != "rect" {
				p.note("clip-path with element " + t.name)
			}
			continue
		}
		if n > 0 && (s.clipEvenOdd || out.EvenOdd) {
			p.note("clip-path with several shapes and clip-rule evenodd")
		}
		out.EvenOdd = s.clipEvenOdd
		if p.points += len(path.Pts); p.points > maxPoints {
			return nil, tooLarge()
		}
		out.Path.add(path.transform(cm))
		n++
	}
	clips := []Clip{out}
	if cs.clip != "" {
		more, err := p.clip(cs.clip, st, m, box, depth+1)
		if err != nil {
			return nil, err
		}
		clips = append(clips, more...)
	}
	return clips, nil
}
