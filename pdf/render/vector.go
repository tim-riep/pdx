package render

import (
	"math"
	"strconv"

	"github.com/tim-riep/pdx/msg"
	"github.com/tim-riep/pdx/pdf"
	"github.com/tim-riep/pdx/svg"
)

// vectorScale returns the units of the form per px of the drawing. They are
// points at natural size. Tiny drawings get more so that the five decimals of
// the numbers suffice.
func vectorScale(d *svg.Drawing) float64 {
	return math.Max(0.75, 100/math.Max(d.Width, d.Height))
}

// vector embeds a drawing as a form XObject. As in SVG, y points down in the
// form, the page turns it over.
func (is *imageSet) vector(d *svg.Drawing) (pdf.Ref, error) {
	k := vectorScale(d)
	w := &vectorWriter{d: is.r.d, m: svg.Matrix{k, 0, 0, k, 0, 0}, w: d.Width * k, h: d.Height * k}
	return w.form(d.Items, nil)
}

type vectorWriter struct {
	d    *pdf.Document
	m    svg.Matrix // drawing to form
	w, h float64
}

// vectorForm is a form under construction.
type vectorForm struct {
	*vectorWriter
	c                         pdf.Content
	gstates, patterns, xforms *pdf.Dict
	alpha                     map[[2]float64]pdf.Name
}

func (w *vectorWriter) form(items []svg.Item, group *pdf.Dict) (pdf.Ref, error) {
	f := &vectorForm{vectorWriter: w, gstates: pdf.NewDict(), patterns: pdf.NewDict(), xforms: pdf.NewDict(), alpha: map[[2]float64]pdf.Name{}}
	if err := f.items(items); err != nil {
		return pdf.Ref{}, err
	}
	res := pdf.NewDict()
	if f.gstates.Len() > 0 {
		res.Set("ExtGState", f.gstates)
	}
	if f.patterns.Len() > 0 {
		res.Set("Pattern", f.patterns)
	}
	if f.xforms.Len() > 0 {
		res.Set("XObject", f.xforms)
	}
	dict := pdf.D(
		"Type", pdf.Name("XObject"),
		"Subtype", pdf.Name("Form"),
		"BBox", pdf.Array{pdf.Int(0), pdf.Int(0), pdf.Real(w.w), pdf.Real(w.h)},
		"Resources", res,
	)
	if group != nil {
		dict.Set("Group", group)
	}
	return w.d.Add(pdf.NewFlateStream(dict, f.c.Bytes())), nil
}

func (f *vectorForm) items(items []svg.Item) error {
	for _, it := range items {
		var err error
		switch v := it.(type) {
		case *svg.Shape:
			err = f.shape(v)
		case *svg.Group:
			err = f.group(v)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (f *vectorForm) group(g *svg.Group) error {
	f.c.Save()
	defer f.c.Restore()
	for _, c := range g.Clip {
		if len(c.Path.Ops) == 0 {
			f.c.Rect(0, 0, 0, 0) // an empty clipping path hides everything
		}
		f.path(c.Path, f.m)
		if c.EvenOdd {
			f.c.ClipEvenOdd()
		} else {
			f.c.Clip()
		}
	}
	if g.Opacity >= 1 {
		return f.items(g.Items)
	}
	if err := f.opacity(g.Opacity, g.Opacity); err != nil {
		return err
	}
	// The content is painted as a whole and then made transparent.
	ref, err := f.form(g.Items, pdf.D("Type", pdf.Name("Group"), "S", pdf.Name("Transparency"), "I", pdf.Bool(true)))
	if err != nil {
		return err
	}
	name := pdf.Name("X" + strconv.Itoa(f.xforms.Len()))
	f.xforms.Set(name, ref)
	f.c.XObject(name)
	return nil
}

// opacity sets the constant alpha of fill and stroke.
func (f *vectorForm) opacity(fill, stroke float64) error {
	k := [2]float64{fill, stroke}
	name, ok := f.alpha[k]
	if !ok {
		if err := f.d.Use(pdf.Transparency); err != nil {
			return msg.Errorf("PDX-PDF-224", "drawing with transparency: %w", err)
		}
		name = pdf.Name("G" + strconv.Itoa(len(f.alpha)))
		f.alpha[k] = name
		f.gstates.Set(name, pdf.D("Type", pdf.Name("ExtGState"), "ca", pdf.Real(fill), "CA", pdf.Real(stroke)))
	}
	f.c.ExtGState(name)
	return nil
}

func (f *vectorForm) path(p svg.Path, m svg.Matrix) {
	i := 0
	next := func() svg.Point { i++; return m.Apply(p.Pts[i-1]) }
	for _, op := range p.Ops {
		switch op {
		case svg.Move:
			q := next()
			f.c.MoveTo(q.X, q.Y)
		case svg.Line:
			q := next()
			f.c.LineTo(q.X, q.Y)
		case svg.Curve:
			a, b, c := next(), next(), next()
			f.c.CurveTo(a.X, a.Y, b.X, b.Y, c.X, c.Y)
		case svg.Close:
			f.c.ClosePath()
		}
	}
}

func (f *vectorForm) shape(s *svg.Shape) error {
	f.c.Save()
	defer f.c.Restore()
	so := 1.0
	if s.Stroke != nil {
		so = s.Stroke.Opacity
	}
	if s.Fill != nil && s.FillOpacity < 1 || so < 1 {
		if err := f.opacity(s.FillOpacity, so); err != nil {
			return err
		}
	}
	if s.Fill != nil {
		switch p := s.Fill.(type) {
		case svg.Color:
			f.c.FillRGB(p[0], p[1], p[2])
		case *svg.Gradient:
			f.c.FillPattern(f.gradient(p))
		}
		f.path(s.Path, f.m)
		if s.EvenOdd {
			f.c.FillEvenOdd()
		} else {
			f.c.Fill()
		}
	}
	if st := s.Stroke; st != nil {
		switch p := st.Paint.(type) {
		case svg.Color:
			f.c.StrokeRGB(p[0], p[1], p[2])
		case *svg.Gradient:
			f.c.StrokePattern(f.gradient(p))
		}
		m := f.m.Mul(st.Matrix)
		k := math.Sqrt(math.Abs(m.Det()))
		pm := f.m
		if !similar(m) {
			// The pen is distorted. It is set up in the coordinates of the
			// element, scaled to the size of the form.
			pen := svg.Matrix{m[0] / k, m[1] / k, m[2] / k, m[3] / k, m[4], m[5]}
			f.c.Transform(pen[0], pen[1], pen[2], pen[3], pen[4], pen[5])
			pm = invert(pen).Mul(f.m)
		}
		f.c.LineWidth(st.Width * k)
		if st.Cap != 0 {
			f.c.LineCap(st.Cap)
		}
		if st.Join != 0 {
			f.c.LineJoin(st.Join)
		}
		f.c.MiterLimit(st.Miter)
		if len(st.Dash) > 0 {
			dash := make([]float64, len(st.Dash))
			sum := 0.0
			for i, v := range st.Dash {
				dash[i] = v * k
				sum += dash[i]
			}
			// PDF wants a phase that is not negative.
			phase := math.Mod(st.Phase*k, sum)
			if phase < 0 {
				phase += sum
			}
			f.c.Dash(dash, phase)
		}
		f.path(s.Path, pm)
		f.c.Stroke()
	}
	return nil
}

// similar reports a transform that keeps circles round.
func similar(m svg.Matrix) bool {
	a, b := math.Hypot(m[0], m[1]), math.Hypot(m[2], m[3])
	return math.Abs(a-b) <= 1e-4*a && math.Abs(m[0]*m[2]+m[1]*m[3]) <= 1e-4*a*b
}

func invert(m svg.Matrix) svg.Matrix {
	d := m.Det()
	return svg.Matrix{m[3] / d, -m[1] / d, -m[2] / d, m[0] / d, (m[2]*m[5] - m[3]*m[4]) / d, (m[1]*m[4] - m[0]*m[5]) / d}
}

// gradient adds a shading pattern. Its matrix leads directly to the form.
func (f *vectorForm) gradient(g *svg.Gradient) pdf.Name {
	color := func(c svg.Color) pdf.Array { return pdf.Array{pdf.Real(c[0]), pdf.Real(c[1]), pdf.Real(c[2])} }
	domain := pdf.Array{pdf.Int(0), pdf.Int(1)}
	stops := append([]svg.Stop{{Offset: 0, Color: g.Stops[0].Color}}, g.Stops...)
	stops = append(stops, svg.Stop{Offset: 1, Color: g.Stops[len(g.Stops)-1].Color})
	var fns, bounds, encode pdf.Array
	for i := 1; i < len(stops); i++ {
		a, b := stops[i-1], stops[i]
		if b.Offset-a.Offset < 1e-5 {
			continue // two stops at one place change the color abruptly
		}
		if len(fns) > 0 {
			bounds = append(bounds, pdf.Real(a.Offset))
		}
		encode = append(encode, pdf.Int(0), pdf.Int(1))
		fns = append(fns, pdf.D("FunctionType", pdf.Int(2), "Domain", domain, "C0", color(a.Color), "C1", color(b.Color), "N", pdf.Int(1)))
	}
	fn := fns[0]
	if len(fns) > 1 {
		fn = pdf.D("FunctionType", pdf.Int(3), "Domain", domain, "Functions", fns, "Bounds", bounds, "Encode", encode)
	}
	// The coordinates of a gradient in objectBoundingBox run from 0 to 1, the
	// matrix carries the size. Both are balanced for the five decimals.
	m := f.m.Mul(g.Matrix)
	k := math.Sqrt(math.Abs(m.Det()))
	m = m.Mul(svg.Matrix{1 / k, 0, 0, 1 / k, 0, 0})
	r := func(v float64) pdf.Object { return pdf.Real(v * k) }
	typ, coords := 2, pdf.Array{r(g.X1), r(g.Y1), r(g.X2), r(g.Y2)}
	if g.Radial {
		typ, coords = 3, pdf.Array{r(g.X1), r(g.Y1), pdf.Int(0), r(g.X2), r(g.Y2), r(g.R)}
	}
	matrix := pdf.Array{}
	for _, v := range m {
		matrix = append(matrix, pdf.Real(v))
	}
	name := pdf.Name("P" + strconv.Itoa(f.patterns.Len()))
	f.patterns.Set(name, f.d.Add(pdf.D(
		"Type", pdf.Name("Pattern"),
		"PatternType", pdf.Int(2),
		"Matrix", matrix,
		"Shading", pdf.D(
			"ShadingType", pdf.Int(typ),
			"ColorSpace", pdf.Name("DeviceRGB"),
			"Coords", coords,
			"Extend", pdf.Array{pdf.Bool(true), pdf.Bool(true)},
			"Function", fn,
		),
	)))
	return name
}
