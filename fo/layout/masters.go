package layout

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tim-riep/pdx/fo/tree"
)

// specKind is the kind of a sub-sequence in fo:page-sequence-master.
type specKind uint8

const (
	specSingle specKind = iota
	specRepeat
	specAlternatives
)

// pageSpec is a sub-sequence (sub-sequence-specifier).
type pageSpec struct {
	kind   specKind
	master string
	max    int // -1 unlimited
	conds  []condRef
	node   *tree.Node
}

// condRef is an fo:conditional-page-master-reference.
type condRef struct {
	master   string
	position string // first, last, rest, only, any
	oddEven  string // odd, even, any
	blank    string // blank, not-blank, any
	node     *tree.Node
}

// seqMaster is an fo:page-sequence-master.
type seqMaster struct {
	node  *tree.Node
	specs []pageSpec
}

func (e *engine) readSequenceMaster(n *tree.Node) error {
	name, ok := n.Attr("master-name")
	if !ok || name == "" {
		return tree.Errorf(n, "PDX-FO-307", "master-name is missing")
	}
	if _, dup := e.masters[name]; dup {
		return tree.Errorf(n, "PDX-FO-308", "master-name %q is a duplicate", name)
	}
	if _, dup := e.seqMasters[name]; dup {
		return tree.Errorf(n, "PDX-FO-308", "master-name %q is a duplicate", name)
	}
	sm := &seqMaster{node: n}
	for _, c := range n.Children {
		if c.Kind != tree.Element {
			continue
		}
		max, err := maxRepeats(c)
		if err != nil {
			return err
		}
		switch {
		case c.IsFO("single-page-master-reference"):
			sm.specs = append(sm.specs, pageSpec{kind: specSingle, master: attrOr(c, "master-reference", ""), max: 1, node: c})
		case c.IsFO("repeatable-page-master-reference"):
			sm.specs = append(sm.specs, pageSpec{kind: specRepeat, master: attrOr(c, "master-reference", ""), max: max, node: c})
		case c.IsFO("repeatable-page-master-alternatives"):
			sp := pageSpec{kind: specAlternatives, max: max, node: c}
			for _, cc := range c.Children {
				if !cc.IsFO("conditional-page-master-reference") {
					continue
				}
				sp.conds = append(sp.conds, condRef{
					master:   attrOr(cc, "master-reference", ""),
					position: attrOr(cc, "page-position", "any"),
					oddEven:  attrOr(cc, "odd-or-even", "any"),
					blank:    attrOr(cc, "blank-or-not-blank", "any"),
					node:     cc,
				})
			}
			if len(sp.conds) == 0 {
				return tree.Errorf(c, "PDX-FO-341", "fo:repeatable-page-master-alternatives without fo:conditional-page-master-reference")
			}
			sm.specs = append(sm.specs, sp)
		}
	}
	if len(sm.specs) == 0 {
		return tree.Errorf(n, "PDX-FO-342", "fo:page-sequence-master without sub-sequence")
	}
	e.seqMasters[name] = sm
	return nil
}

func maxRepeats(n *tree.Node) (int, error) {
	v, ok := n.Attr("maximum-repeats")
	if !ok || v == "no-limit" {
		return -1, nil
	}
	m, err := strconv.Atoi(v)
	if err != nil || m < 0 {
		return 0, tree.Errorf(n, "PDX-FO-343", "maximum-repeats %q is invalid", v)
	}
	return m, nil
}

// checkMasters checks that all references point to simple page masters.
func (e *engine) checkMasters() error {
	for _, sm := range e.seqMasters {
		for _, sp := range sm.specs {
			refs := []struct {
				name string
				node *tree.Node
			}{{sp.master, sp.node}}
			if sp.kind == specAlternatives {
				refs = refs[:0]
				for _, c := range sp.conds {
					refs = append(refs, struct {
						name string
						node *tree.Node
					}{c.master, c.node})
				}
			}
			for _, r := range refs {
				if _, ok := e.masters[r.name]; !ok {
					return tree.Errorf(r.node, "PDX-FO-344", "master-reference %q refers to no fo:simple-page-master", r.name)
				}
			}
		}
	}
	return nil
}

// pageCond describes the page to select.
type pageCond struct {
	number int  // page number (for even and odd)
	first  bool // first page of the sequence
	last   bool // last page of the sequence
	blank  bool // blank page without content from the flow
}

// selector selects the page master per page.
type selector struct {
	e      *engine
	simple *master
	sm     *seqMaster
	i      int    // current sub-sequence
	used   int    // pages consumed in the current sub-sequence
	last   string // most recently used master
}

func (e *engine) newSelector(ps *tree.Node, ref string) (*selector, error) {
	if m, ok := e.masters[ref]; ok {
		return &selector{e: e, simple: m}, nil
	}
	if sm, ok := e.seqMasters[ref]; ok {
		return &selector{e: e, sm: sm}, nil
	}
	return nil, tree.Errorf(ps, "PDX-FO-345", "page master %q not found", ref)
}

// pick selects the master for a page. With commit the page is
// consumed, otherwise it only looks ahead.
func (s *selector) pick(c pageCond, commit bool) (*master, error) {
	if s.simple != nil {
		return s.simple, nil
	}
	i, used := s.i, s.used
	for i < len(s.sm.specs) {
		sp := s.sm.specs[i]
		if sp.max >= 0 && used >= sp.max {
			i, used = i+1, 0
			continue
		}
		name := sp.master
		if sp.kind == specAlternatives {
			name = ""
			for _, cr := range sp.conds {
				if cr.matches(c) {
					name = cr.master
					break
				}
			}
			if name == "" {
				// No alternative matches. XSL 1.1 6.4.5 allows continuing to use the
				// most recently used master.
				if s.last == "" {
					return nil, tree.Errorf(sp.node, "PDX-FO-346", "no fo:conditional-page-master-reference matches page %d", c.number)
				}
				name = s.last
			}
		}
		if commit {
			s.i, s.used, s.last = i, used+1, name
		}
		return s.e.masters[name], nil
	}
	// Exhausted sequence: likewise the most recently used master (6.4.5).
	if s.last != "" {
		return s.e.masters[s.last], nil
	}
	return nil, tree.Errorf(s.sm.node, "PDX-FO-347", "page sequence exhausted at page %d, the sub-sequences do not suffice", c.number)
}

func (cr condRef) matches(c pageCond) bool {
	switch cr.position {
	case "first":
		if !c.first {
			return false
		}
	case "last":
		if !c.last {
			return false
		}
	case "rest":
		if c.first || c.last {
			return false
		}
	case "only":
		if !c.first || !c.last {
			return false
		}
	}
	switch cr.oddEven {
	case "odd":
		if c.number%2 == 0 {
			return false
		}
	case "even":
		if c.number%2 != 0 {
			return false
		}
	}
	switch cr.blank {
	case "blank":
		return c.blank
	case "not-blank":
		return !c.blank
	}
	return true
}

// formatNumber formats a page number according to the format attribute of
// the fo:page-sequence (XSL 1.1 7.26.1): 1, 01, i, I, a, A.
func formatNumber(n int, format string) string {
	switch {
	case format == "" || format == "1":
		return strconv.Itoa(n)
	case format == "i":
		return strings.ToLower(roman(n))
	case format == "I":
		return roman(n)
	case format == "a":
		return alpha(n, 'a')
	case format == "A":
		return alpha(n, 'A')
	case strings.Trim(format, "0") == "1":
		return fmt.Sprintf("%0*d", len(format), n)
	}
	return strconv.Itoa(n)
}

func roman(n int) string {
	if n <= 0 || n >= 4000 {
		return strconv.Itoa(n)
	}
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var b strings.Builder
	for i, v := range vals {
		for n >= v {
			b.WriteString(syms[i])
			n -= v
		}
	}
	return b.String()
}

func alpha(n int, base rune) string {
	if n <= 0 {
		return strconv.Itoa(n)
	}
	var r []rune
	for n > 0 {
		n--
		r = append([]rune{base + rune(n%26)}, r...)
		n /= 26
	}
	return string(r)
}
