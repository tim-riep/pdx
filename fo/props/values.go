// Package props resolves XSL-FO properties: lengths, colors, shorthands,
// inheritance and the conversion of margins into indents.
//
// The subset of phase 0 is supported. Expressions such as "2pt + 3mm"
// are not possible yet and lead to an error with position.
package props

import (
	"strconv"
	"strings"

	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/internal/csscolor"
	"github.com/tim-riep/pdx/msg"
)

// Length is a length in millipoints.
type Length = areatree.Length

var units = map[string]float64{
	"pt": 1,
	"mm": 72 / 25.4,
	"cm": 72 / 2.54,
	"in": 72,
	"pc": 12,
	"px": 0.75, // CSS2 reference pixel, 1/96 inch (XSL 1.1 5.9.13.1)
}

// SetPixelSize sets the size of px in points. Only for analyses in tests,
// the default is 0.75 (1/96 inch).
func SetPixelSize(pt float64) { units["px"] = pt }

// ParseLength reads a length. em refers to fontSize, percent to
// percentBase. If percentBase is negative, percentages are not allowed.
func ParseLength(s string, fontSize, percentBase Length) (Length, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, msg.Errorf("PDX-FO-227", "empty length")
	}
	if strings.HasSuffix(s, "%") {
		if percentBase < 0 {
			return 0, msg.Errorf("PDX-FO-228", "percentage %q is not allowed here", s)
		}
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil {
			return 0, msg.Errorf("PDX-FO-229", "invalid percentage %q", s)
		}
		return Length(float64(percentBase) * v / 100), nil
	}
	i := len(s)
	for i > 0 && (s[i-1] >= 'a' && s[i-1] <= 'z') {
		i--
	}
	num, unit := s[:i], s[i:]
	v, err := strconv.ParseFloat(num, 64)
	if err != nil {
		// Expressions such as "0.5in + 1mm" (XSL 1.1 5.9) are evaluated by the
		// expression evaluator. Single tokens that it passes here itself
		// contain no operators.
		if strings.ContainsAny(s, " (*+") || strings.LastIndex(s, "-") > 0 {
			return EvalLength(s, fontSize, percentBase, nil)
		}
		return 0, msg.Errorf("PDX-FO-230", "invalid length %q", s)
	}
	switch unit {
	case "em":
		return Length(v * float64(fontSize)), nil
	case "":
		if v == 0 {
			return 0, nil
		}
		return 0, msg.Errorf("PDX-FO-231", "length %q without unit", s)
	}
	f, ok := units[unit]
	if !ok {
		return 0, msg.Errorf("PDX-FO-232", "unknown unit %q in %q", unit, s)
	}
	return areatree.Points(v * f), nil
}

// ParseColor reads a color. transparent returns ok=false without an error.
// Supported are #rgb, #rrggbb, rgb(), rgb-icc() with RGB fallback and
// the color names from CSS3 and SVG 1.1.
func ParseColor(s string) (c areatree.Color, ok bool, err error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "transparent" {
		return c, false, nil
	}
	if n, found := csscolor.Named[s]; found {
		return rgbOrGray(float64(n>>16)/255, float64(n>>8&255)/255, float64(n&255)/255), true, nil
	}
	if strings.HasPrefix(s, "#") {
		h := s[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) != 6 {
			return c, false, msg.Errorf("PDX-FO-233", "invalid color %q", s)
		}
		n, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return c, false, msg.Errorf("PDX-FO-233", "invalid color %q", s)
		}
		return rgbOrGray(float64(n>>16)/255, float64(n>>8&255)/255, float64(n&255)/255), true, nil
	}
	for _, fn := range []string{"rgb(", "rgb-icc("} {
		if strings.HasPrefix(s, fn) && strings.HasSuffix(s, ")") {
			parts := strings.Split(s[len(fn):len(s)-1], ",")
			if len(parts) < 3 {
				return c, false, msg.Errorf("PDX-FO-233", "invalid color %q", s)
			}
			var v [3]float64
			for i := 0; i < 3; i++ {
				p := strings.TrimSpace(parts[i])
				if strings.HasSuffix(p, "%") {
					f, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 64)
					if err != nil {
						return c, false, msg.Errorf("PDX-FO-233", "invalid color %q", s)
					}
					v[i] = f / 100
				} else {
					f, err := strconv.ParseFloat(p, 64)
					if err != nil {
						return c, false, msg.Errorf("PDX-FO-233", "invalid color %q", s)
					}
					v[i] = f / 255
				}
				v[i] = min(max(v[i], 0), 1)
			}
			return rgbOrGray(v[0], v[1], v[2]), true, nil
		}
	}
	return c, false, msg.Errorf("PDX-FO-234", "unknown color %q", s)
}

// rgbOrGray returns pure gray tones as DeviceGray, which keeps content streams
// short and black text pure black.
func rgbOrGray(r, g, b float64) areatree.Color {
	if r == g && g == b {
		return areatree.GrayColor(round4(r))
	}
	return areatree.RGBColor(round4(r), round4(g), round4(b))
}

func round4(v float64) float64 {
	return float64(int64(v*10000+0.5)) / 10000
}

// splitValues splits a list at spaces without splitting the contents of
// parentheses, such as "1pt solid rgb(1, 2, 3)".
func splitValues(s string) []string {
	var out []string
	depth := 0
	start := -1
	for i, r := range s {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		}
		space := r == ' ' || r == '\t' || r == '\n' || r == '\r'
		if space && depth == 0 {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// expand4 distributes 1 to 4 values to top, right, bottom, left as in CSS.
func expand4(vs []string) ([4]string, error) {
	switch len(vs) {
	case 1:
		return [4]string{vs[0], vs[0], vs[0], vs[0]}, nil
	case 2:
		return [4]string{vs[0], vs[1], vs[0], vs[1]}, nil
	case 3:
		return [4]string{vs[0], vs[1], vs[2], vs[1]}, nil
	case 4:
		return [4]string{vs[0], vs[1], vs[2], vs[3]}, nil
	}
	return [4]string{}, msg.Errorf("PDX-FO-235", "expected 1 to 4 values, found %d", len(vs))
}

var borderStyles = map[string]areatree.BorderStyle{
	"none": areatree.None, "hidden": areatree.Hidden, "solid": areatree.Solid, "dashed": areatree.Dashed,
	"dotted": areatree.Dotted, "double": areatree.Double,
	// groove, ridge, inset and outset are drawn as solid.
	"groove": areatree.Solid, "ridge": areatree.Solid, "inset": areatree.Solid, "outset": areatree.Solid,
}

var borderWidths = map[string]Length{"thin": 500, "medium": 1000, "thick": 2000}

func parseBorderWidth(s string, fontSize Length) (Length, error) {
	if w, ok := borderWidths[s]; ok {
		return w, nil
	}
	return ParseLength(s, fontSize, -1)
}
