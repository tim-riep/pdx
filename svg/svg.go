// Package svg reads the static vector content of SVG files: paths and basic
// shapes with fills, strokes, gradients, clipping, transforms and opacity.
// Text, raster images, filters, masks, patterns, scripts and animations are
// left out and reported.
package svg

import (
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"strings"

	"github.com/tim-riep/pdx/msg"
	"golang.org/x/text/encoding/htmlindex"
)

// Limits against files that expand to huge drawings, such as nested use.
const (
	maxDepth  = 64
	maxShapes = 50_000
	maxPoints = 1_000_000
)

// Drawing is the content of an SVG file. The coordinates run from 0,0 at the
// top left to Width, Height, y points down.
type Drawing struct {
	// Width and Height are the size in px (1/96 inch).
	Width, Height float64
	Items         []Item
	// Unsupported lists content without effect, each finding once.
	Unsupported []string
}

// Item is a *Shape or a *Group.
type Item interface{ item() }

// Group is content with common opacity or clipping.
type Group struct {
	Opacity float64
	// Clip restricts the content to the intersection of the areas.
	Clip  []Clip
	Items []Item
}

// Clip is an area made of paths. EvenOdd applies to all of them.
type Clip struct {
	Path    Path
	EvenOdd bool
}

// Shape is a path with fill and stroke.
type Shape struct {
	// Path holds the coordinates of the drawing.
	Path        Path
	EvenOdd     bool
	Fill        Paint
	FillOpacity float64
	Stroke      *Stroke
}

func (*Group) item() {}
func (*Shape) item() {}

// Stroke describes a stroke. The pen is round in the coordinates of the
// element, Matrix maps them to those of the drawing.
type Stroke struct {
	Paint   Paint
	Opacity float64
	Width   float64
	// Cap and Join use the numbers of PDF: butt/miter 0, round 1,
	// square/bevel 2.
	Cap, Join int
	Miter     float64
	Dash      []float64
	Phase     float64
	Matrix    Matrix
}

// Paint is a Color or a *Gradient, nil means nothing is painted.
type Paint interface{ paint() }

// Color is an sRGB color with values from 0 to 1.
type Color [3]float64

// Gradient is a linear or radial gradient.
type Gradient struct {
	Radial bool
	// X1, Y1, X2, Y2 is the axis of a linear gradient. A radial gradient runs
	// from the focus X1, Y1 to the circle around X2, Y2 with radius R.
	X1, Y1, X2, Y2, R float64
	Matrix            Matrix
	Stops             []Stop
}

// Stop is a color at a position from 0 to 1.
type Stop struct {
	Offset float64
	Color  Color
}

func (Color) paint()     {}
func (*Gradient) paint() {}

// Is reports whether data looks like an SVG file.
func Is(data []byte) bool {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	data = bytes.TrimLeft(data, " \t\r\n")
	if !bytes.HasPrefix(data, []byte("<")) {
		return false
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	d.CharsetReader = charsetReader
	for {
		t, err := d.RawToken()
		if err != nil {
			return false
		}
		if se, ok := t.(xml.StartElement); ok {
			return se.Name.Local == "svg"
		}
	}
}

func charsetReader(label string, r io.Reader) (io.Reader, error) {
	e, err := htmlindex.Get(label)
	if err != nil {
		return nil, err
	}
	return e.NewDecoder().Reader(r), nil
}

// elem is an element of the file.
type elem struct {
	name     string
	attrs    map[string]string
	children []*elem
	text     string
	parent   *elem
}

func hasAttr(e *elem, n string) bool { _, ok := e.attrs[n]; return ok }

func (e *elem) attr(n string) string { return strings.TrimSpace(e.attrs[n]) }

const (
	nsSVG   = "http://www.w3.org/2000/svg"
	nsXLink = "http://www.w3.org/1999/xlink"
)

// foreign marks elements outside the SVG namespace.
const foreign = "?"

func readTree(data []byte) (*elem, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.CharsetReader = charsetReader
	// Illustrator writes its namespaces as entities. They only occur in
	// namespace declarations and never expand further.
	d.Entity = map[string]string{}
	var root, cur *elem
	depth := 0
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, msg.Errorf("PDX-SVG-101", "SVG: not well-formed: %w", err)
		}
		switch v := t.(type) {
		case xml.Directive:
			readEntities(string(v), d.Entity)
		case xml.StartElement:
			if depth++; depth > 4*maxDepth {
				return nil, msg.New("PDX-SVG-102", "SVG: the elements are nested too deeply")
			}
			e := &elem{name: v.Name.Local, attrs: map[string]string{}, parent: cur}
			if v.Name.Space != nsSVG && v.Name.Space != "" {
				e.name = foreign
			}
			for _, a := range v.Attr {
				switch a.Name.Space {
				case "":
					e.attrs[a.Name.Local] = a.Value
				case nsXLink:
					if _, ok := e.attrs["href"]; !ok && a.Name.Local == "href" {
						e.attrs["href"] = a.Value
					}
				}
			}
			if cur != nil {
				cur.children = append(cur.children, e)
			} else if root == nil {
				root = e
			}
			cur = e
		case xml.EndElement:
			depth--
			cur = cur.parent
		case xml.CharData:
			if cur != nil && cur.name == "style" {
				cur.text += string(v)
			}
		}
	}
	if root == nil || root.name != "svg" {
		return nil, msg.New("PDX-SVG-103", "SVG: the root element is not svg")
	}
	return root, nil
}

// readEntities reads the plain entities of a DOCTYPE. Entities with
// references to others are left out, so nothing can multiply.
func readEntities(s string, m map[string]string) {
	for {
		i := strings.Index(s, "<!ENTITY")
		if i < 0 {
			return
		}
		s = s[i+len("<!ENTITY"):]
		f := strings.Fields(s)
		if len(f) < 2 {
			return
		}
		q := strings.IndexAny(s, `"'`)
		if q < 0 {
			return
		}
		end := strings.IndexByte(s[q+1:], s[q])
		if end < 0 {
			return
		}
		if v := s[q+1 : q+1+end]; !strings.ContainsAny(v, "&%<") && len(v) < 1000 && f[0] != "%" {
			m[f[0]] = v
		}
		s = s[q+1+end:]
	}
}

// Parse reads an SVG file.
func Parse(data []byte) (*Drawing, error) {
	root, err := readTree(data)
	if err != nil {
		return nil, err
	}
	p := &parser{ids: map[string]*elem{}, seen: map[string]bool{}, d: &Drawing{}}
	p.index(root)
	x, y, w, h, hasBox := viewBox(root)
	size := func(name string, other string, box, otherBox float64) float64 {
		v := root.attr(name)
		if v != "" && !strings.HasSuffix(v, "%") {
			if l, ok := length(v, 0, 16); ok {
				return l
			}
		}
		if hasBox {
			// Only one of the two is given: keep the proportions.
			if o, ok := length(root.attr(other), 0, 16); ok && o > 0 && !strings.HasSuffix(root.attr(other), "%") {
				return o * box / otherBox
			}
			return box
		}
		return 0
	}
	p.d.Width, p.d.Height = size("width", "height", w, h), size("height", "width", h, w)
	if !(p.d.Width > 0 && p.d.Height > 0) || p.d.Width > 1e7 || p.d.Height > 1e7 {
		return nil, msg.New("PDX-SVG-104", "SVG: the size is missing, expected width and height or viewBox")
	}
	m := Identity
	if hasBox {
		m = fit(x, y, w, h, 0, 0, p.d.Width, p.d.Height, root.attr("preserveAspectRatio"))
	} else {
		w, h = p.d.Width, p.d.Height
	}
	st := initial()
	st.vw, st.vh = w, h
	st, err = p.style(root, st)
	if err != nil {
		return nil, err
	}
	p.d.Items, err = p.children(root, st, m, 0)
	if err != nil {
		return nil, err
	}
	return p.d, nil
}

// viewBox reads the viewBox of an element.
func viewBox(e *elem) (x, y, w, h float64, ok bool) {
	v := numbers(e.attr("viewBox"))
	if len(v) != 4 || v[2] <= 0 || v[3] <= 0 {
		return 0, 0, 0, 0, false
	}
	return v[0], v[1], v[2], v[3], true
}

// fit returns the transform of a viewBox to a viewport (SVG 1.1 7.8).
func fit(x, y, w, h, vx, vy, vw, vh float64, par string) Matrix {
	sx, sy := vw/w, vh/h
	f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(par), "defer "))
	align := "xMidYMid"
	if len(f) > 0 {
		align = f[0]
	}
	if align != "none" {
		s := math.Min(sx, sy)
		if len(f) > 1 && f[1] == "slice" {
			s = math.Max(sx, sy)
		}
		dx, dy := vw-w*s, vh-h*s
		part := func(min, max string) float64 {
			switch {
			case strings.Contains(align, min):
				return 0
			case strings.Contains(align, max):
				return 1
			}
			return 0.5
		}
		return Matrix{s, 0, 0, s, vx + dx*part("xMin", "xMax") - x*s, vy + dy*part("YMin", "YMax") - y*s}
	}
	return Matrix{sx, 0, 0, sy, vx - x*sx, vy - y*sy}
}
