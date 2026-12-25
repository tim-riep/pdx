package svg

import (
	"math"
	"strconv"
	"strings"
)

// Matrix maps x, y to A·x+C·y+E, B·x+D·y+F.
type Matrix [6]float64

// Identity changes nothing.
var Identity = Matrix{1, 0, 0, 1, 0, 0}

// Mul returns the transform that applies n first and then m.
func (m Matrix) Mul(n Matrix) Matrix {
	return Matrix{
		m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

// Apply maps a point.
func (m Matrix) Apply(p Point) Point {
	return Point{m[0]*p.X + m[2]*p.Y + m[4], m[1]*p.X + m[3]*p.Y + m[5]}
}

// Det is the factor by which areas change.
func (m Matrix) Det() float64 { return m[0]*m[3] - m[1]*m[2] }

// Point is a point in the drawing.
type Point struct{ X, Y float64 }

// Path is a sequence of segments. Move and Line take one point, Curve
// three, Close none.
type Path struct {
	Ops []byte
	Pts []Point
}

// The operators of a Path.
const (
	Move  byte = 'M'
	Line  byte = 'L'
	Curve byte = 'C'
	Close byte = 'Z'
)

func (p *Path) move(q Point)        { p.Ops = append(p.Ops, Move); p.Pts = append(p.Pts, q) }
func (p *Path) line(q Point)        { p.Ops = append(p.Ops, Line); p.Pts = append(p.Pts, q) }
func (p *Path) curve(a, b, c Point) { p.Ops = append(p.Ops, Curve); p.Pts = append(p.Pts, a, b, c) }
func (p *Path) close()              { p.Ops = append(p.Ops, Close) }
func (p *Path) add(q Path)          { p.Ops = append(p.Ops, q.Ops...); p.Pts = append(p.Pts, q.Pts...) }

func (p Path) transform(m Matrix) Path {
	out := Path{Ops: p.Ops, Pts: make([]Point, len(p.Pts))}
	for i, q := range p.Pts {
		out.Pts[i] = m.Apply(q)
	}
	return out
}

// bounds returns the extent. Curves count with their extremes.
func (p Path) bounds() (x0, y0, x1, y1 float64, ok bool) {
	x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	put := func(q Point) {
		x0, y0, x1, y1 = math.Min(x0, q.X), math.Min(y0, q.Y), math.Max(x1, q.X), math.Max(y1, q.Y)
	}
	i := 0
	var cur Point
	for _, op := range p.Ops {
		switch op {
		case Move, Line:
			cur = p.Pts[i]
			put(cur)
			i++
		case Curve:
			a, b, c := p.Pts[i], p.Pts[i+1], p.Pts[i+2]
			for _, t := range append(extremes(cur.X, a.X, b.X, c.X), extremes(cur.Y, a.Y, b.Y, c.Y)...) {
				u := 1 - t
				f := func(p0, p1, p2, p3 float64) float64 {
					return u*u*u*p0 + 3*u*u*t*p1 + 3*u*t*t*p2 + t*t*t*p3
				}
				put(Point{f(cur.X, a.X, b.X, c.X), f(cur.Y, a.Y, b.Y, c.Y)})
			}
			cur = c
			put(cur)
			i += 3
		}
	}
	return x0, y0, x1, y1, x1 >= x0
}

// extremes returns the parameters between 0 and 1 where a cubic turns.
func extremes(p0, p1, p2, p3 float64) []float64 {
	a := -p0 + 3*p1 - 3*p2 + p3
	b := 2 * (p0 - 2*p1 + p2)
	c := p1 - p0
	var ts []float64
	if math.Abs(a) < 1e-12 {
		if b != 0 {
			ts = append(ts, -c/b)
		}
	} else if d := b*b - 4*a*c; d >= 0 {
		q := math.Sqrt(d)
		ts = append(ts, (-b+q)/(2*a), (-b-q)/(2*a))
	}
	var out []float64
	for _, t := range ts {
		if t > 0 && t < 1 {
			out = append(out, t)
		}
	}
	return out
}

// scanner reads the numbers of path data, transforms and point lists.
type scanner struct {
	s string
	i int
}

func (s *scanner) space() {
	for s.i < len(s.s) && strings.IndexByte(" \t\r\n\f,", s.s[s.i]) >= 0 {
		s.i++
	}
}

func (s *scanner) number() (float64, bool) {
	s.space()
	start := s.i
	if s.i < len(s.s) && (s.s[s.i] == '+' || s.s[s.i] == '-') {
		s.i++
	}
	digits, dot := 0, false
	for ; s.i < len(s.s); s.i++ {
		c := s.s[s.i]
		if c >= '0' && c <= '9' {
			digits++
		} else if c == '.' && !dot {
			dot = true
		} else {
			break
		}
	}
	if digits == 0 {
		s.i = start
		return 0, false
	}
	if s.i < len(s.s) && (s.s[s.i] == 'e' || s.s[s.i] == 'E') {
		j := s.i + 1
		if j < len(s.s) && (s.s[j] == '+' || s.s[j] == '-') {
			j++
		}
		if j < len(s.s) && s.s[j] >= '0' && s.s[j] <= '9' {
			for j < len(s.s) && s.s[j] >= '0' && s.s[j] <= '9' {
				j++
			}
			s.i = j
		}
	}
	v, err := strconv.ParseFloat(s.s[start:s.i], 64)
	if err != nil || math.IsInf(v, 0) || math.Abs(v) > 1e12 {
		s.i = start
		return 0, false
	}
	return v, true
}

// flag reads 0 or 1 of an arc, which may stand without separators.
func (s *scanner) flag() (bool, bool) {
	s.space()
	if s.i < len(s.s) && (s.s[s.i] == '0' || s.s[s.i] == '1') {
		s.i++
		return s.s[s.i-1] == '1', true
	}
	return false, false
}

func numbers(s string) []float64 {
	sc := scanner{s: s}
	var out []float64
	for {
		v, ok := sc.number()
		if !ok {
			return out
		}
		out = append(out, v)
	}
}

// length reads a length in px. Percentages refer to ref.
func length(s string, ref, em float64) (float64, bool) {
	sc := scanner{s: strings.TrimSpace(s)}
	v, ok := sc.number()
	if !ok {
		return 0, false
	}
	switch strings.TrimSpace(sc.s[sc.i:]) {
	case "", "px":
		return v, true
	case "pt":
		return v * 96 / 72, true
	case "pc":
		return v * 16, true
	case "in":
		return v * 96, true
	case "cm":
		return v * 96 / 2.54, true
	case "mm":
		return v * 96 / 25.4, true
	case "Q":
		return v * 96 / 101.6, true
	case "em", "rem":
		return v * em, true
	case "ex":
		return v * em / 2, true
	case "%":
		return v * ref / 100, true
	}
	return 0, false
}

// parseTransform reads a transform list. ok is false on an error.
func parseTransform(s string) (Matrix, bool) {
	m := Identity
	sc := scanner{s: s}
	for {
		sc.space()
		if sc.i >= len(sc.s) {
			return m, true
		}
		open := strings.IndexByte(sc.s[sc.i:], '(')
		if open < 0 {
			return m, false
		}
		name := strings.TrimSpace(sc.s[sc.i : sc.i+open])
		sc.i += open + 1
		var v []float64
		for {
			x, ok := sc.number()
			if !ok {
				break
			}
			v = append(v, x)
			for _, u := range []string{"px", "deg"} { // CSS notation
				if strings.HasPrefix(sc.s[sc.i:], u) {
					sc.i += len(u)
				}
			}
		}
		sc.space()
		if sc.i >= len(sc.s) || sc.s[sc.i] != ')' {
			return m, false
		}
		sc.i++
		at := func(i int, def float64) float64 {
			if i < len(v) {
				return v[i]
			}
			return def
		}
		if len(v) == 0 {
			return m, false
		}
		rad := v[0] * math.Pi / 180
		switch name {
		case "matrix":
			if len(v) != 6 {
				return m, false
			}
			m = m.Mul(Matrix(v))
		case "translate":
			m = m.Mul(Matrix{1, 0, 0, 1, v[0], at(1, 0)})
		case "scale":
			m = m.Mul(Matrix{v[0], 0, 0, at(1, v[0]), 0, 0})
		case "rotate":
			sin, cos := math.Sincos(rad)
			cx, cy := at(1, 0), at(2, 0)
			m = m.Mul(Matrix{1, 0, 0, 1, cx, cy}).Mul(Matrix{cos, sin, -sin, cos, 0, 0}).Mul(Matrix{1, 0, 0, 1, -cx, -cy})
		case "skewX":
			m = m.Mul(Matrix{1, 0, math.Tan(rad), 1, 0, 0})
		case "skewY":
			m = m.Mul(Matrix{1, math.Tan(rad), 0, 1, 0, 0})
		default:
			return m, false
		}
	}
}

// parsePath reads path data (SVG 1.1 8.3). On an error the part before it
// applies, as the specification requires, and ok is false.
func parsePath(d string) (p Path, ok bool) {
	s := scanner{s: d}
	var cur, start, ctrl Point
	var last byte // previous command, upper case
	cmd := byte(0)
	first := true
	for {
		s.space()
		if s.i >= len(s.s) {
			return p, true
		}
		c := s.s[s.i]
		explicit := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if explicit {
			cmd = c
			s.i++
		} else {
			switch cmd {
			case 0, 'z', 'Z':
				return p, false
			case 'm':
				cmd = 'l'
			case 'M':
				cmd = 'L'
			}
		}
		up := cmd &^ 0x20
		if first && up != 'M' {
			return p, false
		}
		rel := cmd != up
		n, known := map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'C': 6, 'S': 4, 'Q': 4, 'T': 2, 'A': 7, 'Z': 0}[up]
		if !known {
			return p, false
		}
		var v [7]float64
		for i := 0; i < n; i++ {
			var good bool
			if up == 'A' && (i == 3 || i == 4) {
				var f bool
				if f, good = s.flag(); f {
					v[i] = 1
				}
			} else {
				v[i], good = s.number()
			}
			if !good {
				return p, false
			}
		}
		pt := func(i int) Point {
			if rel {
				return Point{cur.X + v[i], cur.Y + v[i+1]}
			}
			return Point{v[i], v[i+1]}
		}
		// After a closed subpath a new one starts at the same point.
		if last == 'Z' && up != 'M' && up != 'Z' {
			p.move(cur)
		}
		first = false
		switch up {
		case 'M':
			cur = pt(0)
			start = cur
			p.move(cur)
		case 'L':
			cur = pt(0)
			p.line(cur)
		case 'H':
			if rel {
				v[0] += cur.X
			}
			cur.X = v[0]
			p.line(cur)
		case 'V':
			if rel {
				v[0] += cur.Y
			}
			cur.Y = v[0]
			p.line(cur)
		case 'C', 'S':
			a, k := cur, 0
			if up == 'C' {
				a, k = pt(0), 2
			} else if last == 'C' || last == 'S' {
				a = Point{2*cur.X - ctrl.X, 2*cur.Y - ctrl.Y}
			}
			b, e := pt(k), pt(k+2)
			p.curve(a, b, e)
			ctrl, cur = b, e
		case 'Q', 'T':
			q, k := cur, 0
			if up == 'Q' {
				q, k = pt(0), 2
			} else if last == 'Q' || last == 'T' {
				q = Point{2*cur.X - ctrl.X, 2*cur.Y - ctrl.Y}
			}
			e := pt(k)
			p.curve(Point{cur.X + (q.X-cur.X)*2/3, cur.Y + (q.Y-cur.Y)*2/3}, Point{e.X + (q.X-e.X)*2/3, e.Y + (q.Y-e.Y)*2/3}, e)
			ctrl, cur = q, e
		case 'A':
			e := pt(5)
			p.arc(cur, e, v[0], v[1], v[2], v[3] != 0, v[4] != 0)
			cur = e
		case 'Z':
			if last != 'Z' {
				p.close()
			}
			cur = start
		}
		last = up
	}
}

// arc appends an elliptical arc as curves (SVG 1.1 F.6).
func (p *Path) arc(from, to Point, rx, ry, angle float64, large, sweep bool) {
	rx, ry = math.Abs(rx), math.Abs(ry)
	if from == to {
		return
	}
	if rx == 0 || ry == 0 {
		p.line(to)
		return
	}
	sin, cos := math.Sincos(angle * math.Pi / 180)
	dx, dy := (from.X-to.X)/2, (from.Y-to.Y)/2
	x1, y1 := cos*dx+sin*dy, -sin*dx+cos*dy
	if l := x1*x1/(rx*rx) + y1*y1/(ry*ry); l > 1 {
		rx, ry = rx*math.Sqrt(l), ry*math.Sqrt(l)
	}
	den := rx*rx*y1*y1 + ry*ry*x1*x1
	f := math.Sqrt(math.Max(0, (rx*rx*ry*ry-den)/den))
	if large == sweep {
		f = -f
	}
	cx1, cy1 := f*rx*y1/ry, -f*ry*x1/rx
	cx, cy := cos*cx1-sin*cy1+(from.X+to.X)/2, sin*cx1+cos*cy1+(from.Y+to.Y)/2
	t1 := math.Atan2((y1-cy1)/ry, (x1-cx1)/rx)
	dt := math.Atan2((-y1-cy1)/ry, (-x1-cx1)/rx) - t1
	if sweep && dt < 0 {
		dt += 2 * math.Pi
	} else if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	}
	n := int(math.Ceil(math.Abs(dt)/(math.Pi/2) - 1e-9))
	n = max(n, 1)
	step := dt / float64(n)
	k := 4.0 / 3 * math.Tan(step/4)
	m := Matrix{cos * rx, sin * rx, -sin * ry, cos * ry, cx, cy}
	for i := 0; i < n; i++ {
		s0, c0 := math.Sincos(t1 + float64(i)*step)
		s1, c1 := math.Sincos(t1 + float64(i+1)*step)
		end := m.Apply(Point{c1, s1})
		if i == n-1 {
			end = to
		}
		p.curve(m.Apply(Point{c0 - k*s0, s0 + k*c0}), m.Apply(Point{c1 + k*s1, s1 - k*c1}), end)
	}
}

// ellipse returns a closed ellipse.
func ellipse(cx, cy, rx, ry float64) (p Path) {
	r, l := Point{cx + rx, cy}, Point{cx - rx, cy}
	p.move(r)
	p.arc(r, l, rx, ry, 0, false, true)
	p.arc(l, r, rx, ry, 0, false, true)
	p.close()
	return p
}

// rect returns a rectangle with optionally rounded corners.
func rect(x, y, w, h, rx, ry float64) (p Path) {
	rx, ry = math.Min(rx, w/2), math.Min(ry, h/2)
	if rx <= 0 || ry <= 0 {
		p.move(Point{x, y})
		p.line(Point{x + w, y})
		p.line(Point{x + w, y + h})
		p.line(Point{x, y + h})
		p.close()
		return p
	}
	corner := func(from, to Point) {
		p.line(from)
		p.arc(from, to, rx, ry, 0, false, true)
	}
	p.move(Point{x + rx, y})
	corner(Point{x + w - rx, y}, Point{x + w, y + ry})
	corner(Point{x + w, y + h - ry}, Point{x + w - rx, y + h})
	corner(Point{x + rx, y + h}, Point{x, y + h - ry})
	corner(Point{x, y + ry}, Point{x + rx, y})
	p.close()
	return p
}
