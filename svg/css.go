package svg

import (
	"regexp"
	"sort"
	"strings"
)

// rule is a rule of a style sheet with one simple selector.
type rule struct {
	tag, id string
	classes []string
	decls   []decl
	weight  int
	order   int
}

type decl struct {
	name, value string
	important   bool
}

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	selectorRe = regexp.MustCompile(`^(\*|[A-Za-z][\w-]*)?((?:[.#][\w-]+)*)$`)
	partRe     = regexp.MustCompile(`[.#][\w-]+`)
)

// readCSS reads the rules of a style element. Selectors other than type,
// class and id are reported.
func (p *parser) readCSS(s string) {
	s = cssComment.ReplaceAllString(s, "")
	s = strings.NewReplacer("<!--", "", "-->", "").Replace(s)
	for {
		open := strings.IndexByte(s, '{')
		if open < 0 {
			return
		}
		sel := strings.TrimSpace(s[:open])
		// Nested blocks occur only in at-rules, which are skipped as a whole.
		depth, end := 1, open+1
		for ; end < len(s) && depth > 0; end++ {
			switch s[end] {
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		body := s[open+1 : end]
		body = strings.TrimSuffix(body, "}")
		s = s[end:]
		if i := strings.LastIndexByte(sel, ';'); i >= 0 {
			sel = strings.TrimSpace(sel[i+1:]) // @import, @charset
		}
		if strings.HasPrefix(sel, "@") {
			if !strings.HasPrefix(sel, "@font-face") {
				p.note("style rule " + strings.Fields(sel)[0])
			}
			continue
		}
		decls := declarations(body)
		for _, one := range strings.Split(sel, ",") {
			one = strings.TrimSpace(one)
			m := selectorRe.FindStringSubmatch(one)
			if one == "" || m == nil {
				p.note("style selector " + one)
				continue
			}
			r := rule{decls: decls, order: len(p.rules)}
			if m[1] != "*" && m[1] != "" {
				r.tag = m[1]
				r.weight = 1
			}
			for _, part := range partRe.FindAllString(m[2], -1) {
				if part[0] == '#' {
					r.id = part[1:]
					r.weight += 10000
				} else {
					r.classes = append(r.classes, part[1:])
					r.weight += 100
				}
			}
			p.rules = append(p.rules, r)
		}
	}
}

func declarations(s string) []decl {
	var out []decl
	for _, d := range strings.Split(s, ";") {
		n, v, ok := strings.Cut(d, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		imp := false
		if i := strings.LastIndexByte(v, '!'); i >= 0 && strings.EqualFold(strings.TrimSpace(v[i+1:]), "important") {
			v, imp = strings.TrimSpace(v[:i]), true
		}
		out = append(out, decl{strings.ToLower(strings.TrimSpace(n)), v, imp})
	}
	return out
}

func (r *rule) matches(e *elem) bool {
	if r.tag != "" && r.tag != e.name || r.id != "" && r.id != e.attr("id") {
		return false
	}
	if len(r.classes) == 0 {
		return true
	}
	have := strings.Fields(e.attr("class"))
	for _, c := range r.classes {
		found := false
		for _, h := range have {
			found = found || h == c
		}
		if !found {
			return false
		}
	}
	return true
}

// properties returns the presentation properties of an element: attributes,
// then the style sheet, then the style attribute.
func (p *parser) properties(e *elem) map[string]string {
	out := map[string]string{}
	for k, v := range e.attrs {
		if presentation[k] {
			out[k] = strings.TrimSpace(v)
		}
	}
	var hits []*rule
	for i := range p.rules {
		if p.rules[i].matches(e) {
			hits = append(hits, &p.rules[i])
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].weight != hits[j].weight {
			return hits[i].weight < hits[j].weight
		}
		return hits[i].order < hits[j].order
	})
	inline := declarations(e.attrs["style"])
	for _, imp := range []bool{false, true} {
		for _, r := range hits {
			for _, d := range r.decls {
				if d.important == imp {
					out[d.name] = d.value
				}
			}
		}
		for _, d := range inline {
			if d.important == imp {
				out[d.name] = d.value
			}
		}
	}
	return out
}

// presentation are the attributes that set properties.
var presentation = map[string]bool{"fill": true, "fill-opacity": true, "fill-rule": true, "stroke": true,
	"stroke-opacity": true, "stroke-width": true, "stroke-linecap": true, "stroke-linejoin": true, "stroke-miterlimit": true,
	"stroke-dasharray": true, "stroke-dashoffset": true, "opacity": true, "color": true, "display": true, "visibility": true,
	"clip-path": true, "clip-rule": true, "mask": true, "filter": true, "stop-color": true, "stop-opacity": true,
	"transform": true, "font-size": true, "marker-start": true, "marker-mid": true, "marker-end": true, "marker": true,
	"mix-blend-mode": true, "vector-effect": true}
