package props

import (
	"strconv"
	"strings"

	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/fo/tree"
	"github.com/tim-riep/pdx/msg"
)

// Computed holds the resolved properties of an FO element. Lengths are
// absolute. The first fields are inherited, the others are not.
type Computed struct {
	// env is the context for body-start() and label-end(). It applies to the
	// list item and all descendants (XSL 1.1 5.10.4).
	env *Env

	// Inherited properties.
	FontFamily    string
	FontSize      Length
	FontWeight    int
	Italic        bool
	Color         areatree.Color
	TextAlign     string // start, center, end, justify (left and right are mapped)
	TextAlignLast string
	// LineHeightFactor is set if line-height is given as a number or normal.
	// Then the factor is inherited, not the length.
	LineHeightFactor float64
	LineHeight       Length
	StartIndent      Length
	EndIndent        Length
	TextIndent       Length
	// LastLineEndIndent is added to the end edge of the last line (XSL 1.1
	// 7.16.3).
	LastLineEndIndent Length
	LinefeedPreserve  bool
	Widows            int
	Hyphenate         bool
	HyphenChar        string
	HyphenPush        int
	HyphenRemain      int
	Orphans           int
	Lang              string
	LetterSpacing     Length
	WordSpacing       Length
	// TextTransform is empty, uppercase, lowercase or capitalize.
	TextTransform string
	// Decorations are the lines from text-decoration. The property itself is
	// not inherited, but the lines run through all descendants (XSL 1.1
	// 7.17.4).
	Decorations []Decoration
	// Shift is the distance of the baseline from that of the block, positive
	// upward. baseline-shift adds up over nested inline elements.
	Shift Length
	// DisplayAlign is before, center or after.
	DisplayAlign string

	// Non-inherited properties.
	SpaceBefore, SpaceAfter Length
	// SpaceBeforeMin and SpaceAfterMin are the .minimum component. For
	// a simple value equal to the optimum, for .optimum alone 0pt.
	SpaceBeforeMin, SpaceAfterMin Length
	// SpaceBeforeRetain is set if space-before is retained at the start of a
	// page: with .conditionality="retain" and always if the
	// space comes from margin-top (XSL 1.1 5.3.2).
	SpaceBeforeRetain bool
	// SpaceBeforePrec and SpaceAfterPrec are the .precedence component
	// (XSL 1.1 4.3.1), PrecForce stands for force.
	SpaceBeforePrec, SpaceAfterPrec int
	Padding                         [4]Length
	// Margin holds the computed margins, for inherit on children.
	Margin     [4]Length
	Border     [4]areatree.Border
	Background *areatree.Color
	// Absolute is "absolute" or "fixed" for absolute positioning.
	Absolute                 string
	Top, Left, Right, Bottom *Length
	Width, Height            *Length
}

// Decoration is a line of text-decoration.
type Decoration struct {
	// Line is underline, overline or line-through.
	Line string
	// By holds the properties of the element that sets the line. Its font
	// and color determine the line, so that it runs straight through text in
	// other sizes.
	By *Computed
}

// PrecForce is the value force of the .precedence component.
const PrecForce = 1 << 30

// Root returns the initial values according to XSL 1.1 (font as in Apache
// FOP 12pt sans-serif).
func Root() *Computed {
	return &Computed{
		FontFamily:       "sans-serif",
		FontSize:         12 * areatree.Pt,
		FontWeight:       400,
		Color:            areatree.Black,
		TextAlign:        "start",
		TextAlignLast:    "relative",
		LineHeightFactor: 1.2,
		LineHeight:       areatree.Points(14.4),
		Widows:           2,
		Orphans:          2,
		HyphenChar:       "\u2010",
		HyphenPush:       2,
		HyphenRemain:     2,
		DisplayAlign:     "before",
	}
}

// inherit copies the inherited properties.
func (c *Computed) inherit() *Computed {
	return &Computed{
		env:        c.env,
		FontFamily: c.FontFamily, FontSize: c.FontSize, FontWeight: c.FontWeight, Italic: c.Italic,
		Color: c.Color, TextAlign: c.TextAlign, TextAlignLast: c.TextAlignLast,
		LineHeightFactor: c.LineHeightFactor, LineHeight: c.LineHeight,
		StartIndent: c.StartIndent, EndIndent: c.EndIndent, TextIndent: c.TextIndent, LastLineEndIndent: c.LastLineEndIndent,
		LinefeedPreserve: c.LinefeedPreserve, Lang: c.Lang, Widows: c.Widows, Orphans: c.Orphans,
		Hyphenate: c.Hyphenate, HyphenChar: c.HyphenChar, HyphenPush: c.HyphenPush, HyphenRemain: c.HyphenRemain,
		LetterSpacing: c.LetterSpacing, WordSpacing: c.WordSpacing, TextTransform: c.TextTransform, Decorations: c.Decorations, Shift: c.Shift,
		DisplayAlign: c.DisplayAlign,
	}
}

// fontSizes are the font-size keywords with the factor 1.2
// between adjacent sizes, as recommended by XSL 1.1 7.9.4.
var fontSizes = map[string]float64{
	"xx-small": 12 / 1.2 / 1.2 / 1.2, "x-small": 12 / 1.2 / 1.2, "small": 12 / 1.2, "medium": 12,
	"large": 12 * 1.2, "x-large": 12 * 1.2 * 1.2, "xx-large": 12 * 1.2 * 1.2 * 1.2,
}

// Compute resolves the properties of an element. width is the width
// of the enclosing area for percentages.
func Compute(parent *Computed, n *tree.Node, width Length) (*Computed, error) {
	return ComputeEnv(parent, n, width, nil)
}

// ComputeEnv is Compute with context functions such as body-start().
func ComputeEnv(parent *Computed, n *tree.Node, width Length, env *Env) (*Computed, error) {
	if env == nil {
		env = parent.env
	}
	c := parent.inherit()
	c.env = env
	a := n.Attrs
	fail := func(prop string, err error) error {
		return tree.Errorf(n, "PDX-FO-201", "%s: %v", prop, err)
	}

	// Font size first, because em values depend on it.
	if v, ok := a["font-size"]; ok {
		switch {
		case fontSizes[v] > 0:
			c.FontSize = areatree.Points(fontSizes[v])
		case v == "smaller":
			c.FontSize = Length(float64(parent.FontSize) / 1.2)
		case v == "larger":
			c.FontSize = Length(float64(parent.FontSize) * 1.2)
		default:
			l, err := EvalLength(v, parent.FontSize, parent.FontSize, env)
			if err != nil {
				return nil, fail("font-size", err)
			}
			if l < 0 {
				return nil, fail("font-size", msg.Errorf("PDX-FO-202", "must not be negative"))
			}
			c.FontSize = l
		}
	}
	fs := c.FontSize
	if v, ok := a["font-family"]; ok {
		c.FontFamily = v
	}
	if v, ok := a["font-weight"]; ok {
		switch v {
		case "normal":
			c.FontWeight = 400
		case "bold":
			c.FontWeight = 700
		case "bolder":
			c.FontWeight = min(parent.FontWeight+300, 900)
		case "lighter":
			c.FontWeight = max(parent.FontWeight-300, 100)
		default:
			w, err := strconv.Atoi(v)
			if err != nil || w < 100 || w > 900 {
				return nil, fail("font-weight", msg.Errorf("PDX-FO-203", "invalid value %q", v))
			}
			c.FontWeight = w
		}
	}
	if v, ok := a["font-style"]; ok {
		switch v {
		case "normal":
			c.Italic = false
		case "italic", "oblique", "backslant":
			c.Italic = true
		default:
			return nil, fail("font-style", msg.Errorf("PDX-FO-203", "invalid value %q", v))
		}
	}
	if v, ok := a["color"]; ok {
		col, set, err := ParseColor(v)
		if err != nil {
			return nil, fail("color", err)
		}
		if set {
			c.Color = col
		}
	}
	if v, ok := a["text-align"]; ok {
		al, err := align(v)
		if err != nil {
			return nil, fail("text-align", err)
		}
		c.TextAlign = al
	}
	if v, ok := a["text-align-last"]; ok {
		if v == "relative" {
			c.TextAlignLast = v
		} else {
			al, err := align(v)
			if err != nil {
				return nil, fail("text-align-last", err)
			}
			c.TextAlignLast = al
		}
	}
	// line-height: factor or length. An inherited factor applies with the
	// element's own font size.
	if v, ok := a["line-height"]; ok {
		if v == "normal" {
			c.LineHeightFactor = 1.2
		} else if f, err := strconv.ParseFloat(v, 64); err == nil {
			c.LineHeightFactor = f
		} else {
			l, err := EvalLength(v, fs, fs, env)
			if err != nil {
				return nil, fail("line-height", err)
			}
			c.LineHeightFactor, c.LineHeight = 0, l
		}
	}
	if c.LineHeightFactor > 0 {
		c.LineHeight = Length(float64(fs) * c.LineHeightFactor)
	}
	if v, ok := a["hyphenate"]; ok {
		switch v {
		case "true":
			c.Hyphenate = true
		case "false":
			c.Hyphenate = false
		default:
			return nil, fail("hyphenate", msg.Errorf("PDX-FO-203", "invalid value %q", v))
		}
	}
	if v, ok := a["hyphenation-character"]; ok && v != "" {
		c.HyphenChar = v
	}
	for _, wo := range []struct {
		name string
		dst  *int
	}{{"widows", &c.Widows}, {"orphans", &c.Orphans},
		{"hyphenation-push-character-count", &c.HyphenPush}, {"hyphenation-remain-character-count", &c.HyphenRemain}} {
		if v, ok := a[wo.name]; ok {
			k, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil || k < 0 {
				return nil, fail(wo.name, msg.Errorf("PDX-FO-203", "invalid value %q", v))
			}
			*wo.dst = k
		}
	}
	if v, ok := a["display-align"]; ok {
		switch v = strings.TrimSpace(v); v {
		case "auto", "before":
			c.DisplayAlign = "before"
		case "center", "after":
			c.DisplayAlign = v
		default:
			return nil, fail("display-align", msg.Errorf("PDX-FO-203", "invalid value %q", v))
		}
	}
	if v, ok := a["linefeed-treatment"]; ok {
		c.LinefeedPreserve = v == "preserve"
	}
	if v, ok := a["white-space"]; ok && v == "pre" {
		c.LinefeedPreserve = true
	}
	c.Lang = Language(n, c.Lang)

	if err := c.textProps(n, parent, env); err != nil {
		return nil, err
	}
	if err := c.boxProps(n, parent, width, env); err != nil {
		return nil, err
	}
	return c, nil
}

// Offsets of super and sub in relation to the font size of the parent
// element. XSL 1.1 7.14.3 leaves them to the font, browsers use these.
const (
	superShift = 1.0 / 3
	subShift   = 1.0 / 5
)

// inlineElements can have a baseline-shift.
var inlineElements = map[string]bool{"inline": true, "basic-link": true, "external-graphic": true,
	"instream-foreign-object": true, "page-number": true, "page-number-citation": true,
	"page-number-citation-last": true, "leader": true}

// textProps resolves spacing, case, decoration and baseline shift.
func (c *Computed) textProps(n *tree.Node, parent *Computed, env *Env) error {
	a := n.Attrs
	for _, sp := range []struct {
		name string
		dst  *Length
	}{{"letter-spacing", &c.LetterSpacing}, {"word-spacing", &c.WordSpacing}} {
		v, ok := a[sp.name]
		if !ok {
			v, ok = a[sp.name+".optimum"]
		}
		if !ok {
			continue
		}
		if v = strings.TrimSpace(v); v == "normal" {
			*sp.dst = 0
			continue
		}
		l, err := EvalLength(v, c.FontSize, -1, env)
		if err != nil {
			return tree.Errorf(n, "PDX-FO-201", "%s: %v", sp.name, err)
		}
		*sp.dst = l
	}
	if v, ok := a["text-transform"]; ok {
		switch v = strings.TrimSpace(v); v {
		case "none":
			c.TextTransform = ""
		case "uppercase", "lowercase", "capitalize":
			c.TextTransform = v
		default:
			return tree.Errorf(n, "PDX-FO-201", "%s: %v", "text-transform", msg.Errorf("PDX-FO-203", "invalid value %q", v))
		}
	}
	if inlineElements[n.Name] {
		v, ok := a["baseline-shift"]
		if !ok {
			// The CSS2 shorthand vertical-align (XSL 1.1 7.31.22).
			if v, ok = a["vertical-align"]; ok && !IsShift(v) {
				ok = false // reported by Check
			}
		}
		if ok {
			switch v = strings.TrimSpace(v); v {
			case "baseline":
			case "super":
				c.Shift += Length(float64(parent.FontSize) * superShift)
			case "sub":
				c.Shift -= Length(float64(parent.FontSize) * subShift)
			default:
				l, err := EvalLength(v, c.FontSize, parent.LineHeight, env)
				if err != nil {
					return tree.Errorf(n, "PDX-FO-201", "%s: %v", "baseline-shift", err)
				}
				c.Shift += l
			}
		}
	}
	if v, ok := a["text-decoration"]; ok {
		for _, w := range strings.Fields(v) {
			line, off := strings.CutPrefix(w, "no-")
			switch {
			case w == "none":
				// As in Apache FOP none also ends the lines of the ancestors.
				c.Decorations = nil
				continue
			case w == "blink" || w == "no-blink":
				continue // no effect on paper
			case line != "underline" && line != "overline" && line != "line-through":
				return tree.Errorf(n, "PDX-FO-201", "%s: %v", "text-decoration", msg.Errorf("PDX-FO-203", "invalid value %q", v))
			}
			var ds []Decoration
			for _, d := range c.Decorations {
				if d.Line != line {
					ds = append(ds, d)
				}
			}
			if !off {
				ds = append(ds, Decoration{Line: line, By: c})
			}
			c.Decorations = ds
		}
	}
	return nil
}

// IsShift reports whether a value of vertical-align only shifts the
// baseline. The other values align with the line or a table row.
func IsShift(v string) bool {
	switch v = strings.TrimSpace(v); v {
	case "baseline", "sub", "super":
		return true
	case "top", "bottom", "middle", "text-top", "text-bottom":
		return false
	}
	return true
}

func align(v string) (string, error) {
	switch v {
	case "start", "left", "inside":
		return "start", nil
	case "end", "right", "outside":
		return "end", nil
	case "center", "justify":
		return v, nil
	}
	return "", msg.Errorf("PDX-FO-203", "invalid value %q", v)
}

// sides maps the identifiers of the four sides (writing mode lr-tb).
var sides = [4][]string{
	areatree.Top:    {"top", "before"},
	areatree.Right:  {"right", "end"},
	areatree.Bottom: {"bottom", "after"},
	areatree.Left:   {"left", "start"},
}

// lookupSide looks up prop-side, such as padding-top or padding-before.
func lookupSide(a map[string]string, prefix string, side int, suffix string) (string, bool) {
	for _, s := range sides[side] {
		k := prefix + "-" + s
		if suffix != "" {
			k += "-" + suffix
		}
		if v, ok := a[k]; ok {
			return v, true
		}
		// Component form such as padding-before.length.
		if v, ok := a[k+".length"]; ok {
			return v, true
		}
	}
	return "", false
}

func (c *Computed) boxProps(n *tree.Node, parent *Computed, width Length, env *Env) error {
	a := n.Attrs
	fs := c.FontSize
	fail := func(prop string, err error) error { return tree.Errorf(n, "PDX-FO-201", "%s: %v", prop, err) }
	length := func(prop, v string) (Length, error) {
		l, err := EvalLength(v, fs, width, env)
		if err != nil {
			return 0, fail(prop, err)
		}
		return l, nil
	}

	// Padding.
	if v, ok := a["padding"]; ok {
		vs, err := expand4(splitValues(v))
		if err != nil {
			return fail("padding", err)
		}
		for i, s := range vs {
			if s == "inherit" {
				c.Padding[i] = parent.Padding[i]
				continue
			}
			if c.Padding[i], err = length("padding", s); err != nil {
				return err
			}
		}
	}
	for side := 0; side < 4; side++ {
		if v, ok := lookupSide(a, "padding", side, ""); ok {
			// inherit takes the computed value of the parent element
			// (XSL 1.1 5.1.4), percentages are already resolved there.
			if strings.TrimSpace(v) == "inherit" {
				c.Padding[side] = parent.Padding[side]
				continue
			}
			l, err := length("padding", v)
			if err != nil {
				return err
			}
			c.Padding[side] = l
		}
	}

	// Borders: shorthand border, border-side, border-width/style/color, single values.
	var bw [4]Length
	var bs [4]areatree.BorderStyle
	var bc [4]areatree.Color
	for i := range bc {
		bc[i] = c.Color
		bw[i] = 1000 // medium
	}
	applyBorder := func(side int, v string) error {
		for _, part := range splitValues(v) {
			if st, ok := borderStyles[part]; ok {
				bs[side] = st
				continue
			}
			if col, set, err := ParseColor(part); err == nil {
				if set {
					bc[side] = col
				}
				continue
			}
			w, err := parseBorderWidth(part, fs)
			if err != nil {
				return fail("border", msg.Errorf("PDX-FO-204", "value %q not understood", part))
			}
			bw[side] = w
		}
		return nil
	}
	if v, ok := a["border"]; ok {
		for side := 0; side < 4; side++ {
			if err := applyBorder(side, v); err != nil {
				return err
			}
		}
	}
	for _, kind := range []string{"width", "style", "color"} {
		v, ok := a["border-"+kind]
		if !ok {
			continue
		}
		vs, err := expand4(splitValues(v))
		if err != nil {
			return fail("border-"+kind, err)
		}
		for side, s := range vs {
			if err := c.borderPart(kind, s, side, &bw, &bs, &bc); err != nil {
				return fail("border-"+kind, err)
			}
		}
	}
	for side := 0; side < 4; side++ {
		if v, ok := lookupSide(a, "border", side, ""); ok {
			if err := applyBorder(side, v); err != nil {
				return err
			}
		}
		for _, kind := range []string{"width", "style", "color"} {
			if v, ok := lookupSide(a, "border", side, kind); ok {
				if err := c.borderPart(kind, v, side, &bw, &bs, &bc); err != nil {
					return fail("border-"+kind, err)
				}
			}
		}
	}
	for i := 0; i < 4; i++ {
		if bs[i] != areatree.None {
			c.Border[i] = areatree.Border{Width: bw[i], Style: bs[i], Color: bc[i]}
		}
	}

	if v, ok := a["background-color"]; ok {
		col, set, err := ParseColor(v)
		if err != nil {
			return fail("background-color", err)
		}
		if set {
			c.Background = &col
		}
	}

	// Margins. margin-top and margin-bottom act like space-before and
	// space-after, margin-left and margin-right set the indents (XSL 1.1
	// 5.3.2).
	// auto yields 0pt for blocks (XSL 1.1 5.3.2 and CSS2 10.3.3 with
	// automatic width).
	marginLen := func(name, s string, side int) (Length, error) {
		switch strings.TrimSpace(s) {
		case "auto":
			return 0, nil
		case "inherit":
			return parent.Margin[side], nil
		}
		return length(name, s)
	}
	var margin [4]*Length
	if v, ok := a["margin"]; ok {
		vs, err := expand4(splitValues(v))
		if err != nil {
			return fail("margin", err)
		}
		for i, s := range vs {
			l, err := marginLen("margin", s, i)
			if err != nil {
				return err
			}
			margin[i] = &l
		}
	}
	for side, name := range []string{"margin-top", "margin-right", "margin-bottom", "margin-left"} {
		if v, ok := a[name]; ok {
			l, err := marginLen(name, v, side)
			if err != nil {
				return err
			}
			margin[side] = &l
		}
	}
	for side, m := range margin {
		if m != nil {
			c.Margin[side] = *m
		}
	}
	bwid := func(side int) Length {
		if c.Border[side].Visible() {
			return c.Border[side].Width
		}
		return 0
	}
	if margin[areatree.Left] != nil {
		c.StartIndent = parent.StartIndent + *margin[areatree.Left] + bwid(areatree.Left) + c.Padding[areatree.Left]
	}
	if margin[areatree.Right] != nil {
		c.EndIndent = parent.EndIndent + *margin[areatree.Right] + bwid(areatree.Right) + c.Padding[areatree.Right]
	}
	if v, ok := a["start-indent"]; ok {
		l, err := length("start-indent", v)
		if err != nil {
			return err
		}
		c.StartIndent = l
	}
	if v, ok := a["end-indent"]; ok {
		l, err := length("end-indent", v)
		if err != nil {
			return err
		}
		c.EndIndent = l
	}
	if v, ok := a["text-indent"]; ok {
		l, err := length("text-indent", v)
		if err != nil {
			return err
		}
		c.TextIndent = l
	}
	if v, ok := a["last-line-end-indent"]; ok {
		l, err := length("last-line-end-indent", v)
		if err != nil {
			return err
		}
		c.LastLineEndIndent = l
	}
	c.SpaceBeforeMin, c.SpaceAfterMin = -1, -1
	if margin[areatree.Top] != nil {
		c.SpaceBefore = *margin[areatree.Top]
		c.SpaceBeforeRetain = true
	}
	if margin[areatree.Bottom] != nil {
		c.SpaceAfter = *margin[areatree.Bottom]
	}
	for _, sp := range []struct {
		name     string
		dst, min *Length
	}{{"space-before", &c.SpaceBefore, &c.SpaceBeforeMin}, {"space-after", &c.SpaceAfter, &c.SpaceAfterMin}} {
		v, ok := a[sp.name]
		if !ok {
			// Without .minimum the initial value 0pt remains (XSL 1.1 7.11.5).
			if v, ok = a[sp.name+".optimum"]; ok {
				*sp.min = 0
			}
		}
		if ok {
			l, err := length(sp.name, v)
			if err != nil {
				return err
			}
			*sp.dst = l
			if sp.name == "space-before" {
				c.SpaceBeforeRetain = false
			}
		}
		if v, ok := a[sp.name+".minimum"]; ok {
			l, err := length(sp.name+".minimum", v)
			if err != nil {
				return err
			}
			*sp.min = l
		}
	}
	if c.SpaceBeforeMin < 0 || c.SpaceBeforeMin > c.SpaceBefore {
		c.SpaceBeforeMin = c.SpaceBefore
	}
	if c.SpaceAfterMin < 0 || c.SpaceAfterMin > c.SpaceAfter {
		c.SpaceAfterMin = c.SpaceAfter
	}
	if v, ok := a["space-before.conditionality"]; ok {
		c.SpaceBeforeRetain = strings.TrimSpace(v) == "retain"
	}
	for _, sp := range []struct {
		name string
		dst  *int
	}{{"space-before.precedence", &c.SpaceBeforePrec}, {"space-after.precedence", &c.SpaceAfterPrec}} {
		v, ok := a[sp.name]
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if v == "force" {
			*sp.dst = PrecForce
			continue
		}
		k, err := strconv.Atoi(v)
		if err != nil {
			return fail(sp.name, msg.Errorf("PDX-FO-203", "invalid value %q", v))
		}
		*sp.dst = k
	}

	// Positioning and size. The CSS2 shorthand position (XSL 1.1
	// 7.31.20) applies if absolute-position is missing.
	if v, ok := a["position"]; ok {
		if _, set := a["absolute-position"]; !set {
			switch v {
			case "absolute", "fixed":
				c.Absolute = v
			case "static":
			default:
				return fail("position", msg.Errorf("PDX-FO-205", "value %q is not supported", v))
			}
		}
	}
	if v, ok := a["absolute-position"]; ok {
		switch v {
		case "absolute", "fixed":
			c.Absolute = v
		case "auto":
		default:
			return fail("absolute-position", msg.Errorf("PDX-FO-205", "value %q is not supported", v))
		}
	}
	for _, p := range []struct {
		name string
		dst  **Length
	}{{"top", &c.Top}, {"left", &c.Left}, {"right", &c.Right}, {"bottom", &c.Bottom}, {"width", &c.Width}, {"height", &c.Height}} {
		v, ok := a[p.name]
		if !ok || v == "auto" {
			continue
		}
		l, err := length(p.name, v)
		if err != nil {
			return err
		}
		*p.dst = &l
	}
	// inline-progression-dimension and block-progression-dimension are
	// width and height in writing mode lr-tb (XSL 1.1 7.15.6, 7.15.14). They
	// take precedence, of the components optimum counts, else minimum.
	for _, p := range []struct {
		name string
		dst  **Length
	}{{"inline-progression-dimension", &c.Width}, {"block-progression-dimension", &c.Height}} {
		v, ok := a[p.name]
		if !ok || v == "auto" {
			if v, ok = a[p.name+".optimum"]; !ok || v == "auto" {
				if v, ok = a[p.name+".minimum"]; !ok || v == "auto" {
					continue
				}
			}
		}
		l, err := length(p.name, v)
		if err != nil {
			return err
		}
		*p.dst = &l
	}
	return nil
}

func (c *Computed) borderPart(kind, s string, side int, bw *[4]Length, bs *[4]areatree.BorderStyle, bc *[4]areatree.Color) error {
	switch kind {
	case "width":
		w, err := parseBorderWidth(s, c.FontSize)
		if err != nil {
			return err
		}
		bw[side] = w
	case "style":
		st, ok := borderStyles[s]
		if !ok {
			return msg.Errorf("PDX-FO-206", "unknown line style %q", s)
		}
		bs[side] = st
	case "color":
		col, set, err := ParseColor(s)
		if err != nil {
			return err
		}
		if set {
			bc[side] = col
		}
	}
	return nil
}

// BorderWidth returns the visible border width of a side.
func (c *Computed) BorderWidth(side int) Length {
	if c.Border[side].Visible() {
		return c.Border[side].Width
	}
	return 0
}

// Margins reads the margins of a page or region element (margin and
// margin-side). Percentages refer to base.
func Margins(n *tree.Node, base Length) ([4]Length, error) {
	var m [4]Length
	fs := 12 * areatree.Pt
	if v, ok := n.Attrs["margin"]; ok {
		vs, err := expand4(splitValues(v))
		if err != nil {
			return m, tree.Errorf(n, "PDX-FO-207", "margin: %v", err)
		}
		for i, s := range vs {
			l, err := ParseLength(s, fs, base)
			if err != nil {
				return m, tree.Errorf(n, "PDX-FO-207", "margin: %v", err)
			}
			m[i] = l
		}
	}
	for side, name := range []string{"margin-top", "margin-right", "margin-bottom", "margin-left"} {
		if v, ok := n.Attrs[name]; ok {
			l, err := ParseLength(v, fs, base)
			if err != nil {
				return m, tree.Errorf(n, "PDX-FO-201", "%s: %v", name, err)
			}
			m[side] = l
		}
	}
	return m, nil
}

// LengthAttr reads a length attribute or returns def.
func LengthAttr(n *tree.Node, name string, def, fontSize, percentBase Length) (Length, error) {
	v, ok := n.Attrs[name]
	if !ok || v == "auto" {
		return def, nil
	}
	l, err := ParseLength(v, fontSize, percentBase)
	if err != nil {
		return 0, tree.Errorf(n, "PDX-FO-201", "%s: %v", name, err)
	}
	return l, nil
}
