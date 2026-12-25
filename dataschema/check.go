package dataschema

import (
	"encoding/xml"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tim-riep/pdx/msg"
	"github.com/tim-riep/pdx/template"
)

// Level is the severity of a finding.
type Level string

const (
	// Error makes the template unusable for the data schema.
	Error Level = "error"
	// Warning is a notice, the template remains usable.
	Warning Level = "warning"
)

// Finding is a finding of the binding check.
type Finding struct {
	Level     Level
	ID        string
	Line, Col int
	Code      string
	Msg       string
}

func (f Finding) String() string {
	return (&template.Error{ID: f.ID, Line: f.Line, Col: f.Col, Msg: string(f.Level) + ": " + msg.Join(f.Code, f.Msg)}).Error()
}

// HasErrors reports whether the findings include errors.
func HasErrors(fs []Finding) bool {
	for _, f := range fs {
		if f.Level == Error {
			return true
		}
	}
	return false
}

// numeric are the built-in types that format-number processes.
var numeric = map[string]bool{
	"decimal": true, "integer": true, "nonPositiveInteger": true, "negativeInteger": true,
	"long": true, "int": true, "short": true, "byte": true, "nonNegativeInteger": true,
	"unsignedLong": true, "unsignedInt": true, "unsignedShort": true, "unsignedByte": true,
	"positiveInteger": true, "float": true, "double": true,
}

// ctx is the context of a binding: the path of the elements from the root
// to the context node. An empty path stands for the document node.
type ctx []*Decl

type checker struct {
	m       Model
	t       *template.Template
	ns      map[string]string
	formats map[string]string // pattern name to kind
	out     []Finding
	kids    map[*Decl][]*Decl
	open    map[*Decl]bool
	// bound maps template IDs to the declaration of their data node.
	bound map[string]*Decl
}

// Check checks all bindings of the template against the model.
func Check(t *template.Template, m Model) []Finding { return run(t, m).out }

// Bindings returns, per template ID, the declaration of the bound data
// node, as far as it can be resolved statically. The compiler takes, for
// example, the enumeration for choice lists from it.
func Bindings(t *template.Template, m Model) map[string]*Decl { return run(t, m).bound }

func run(t *template.Template, m Model) *checker {
	c := &checker{m: m, t: t, ns: map[string]string{}, formats: map[string]string{},
		kids: map[*Decl][]*Decl{}, open: map[*Decl]bool{}, bound: map[string]*Decl{}}
	root := t.Root
	if nss := root.First("namespaces"); nss != nil {
		for _, n := range nss.Elements("ns") {
			c.ns[n.Get("prefix", "")] = n.Get("uri", "")
		}
	}
	if f := root.First("formats"); f != nil {
		for _, l := range f.Elements("locale") {
			for _, p := range l.Elements("pattern") {
				c.formats[p.Get("name", "")] = p.Get("kind", "")
			}
		}
	}
	start, ok := c.dataRoot()
	if !ok {
		return c
	}
	for _, name := range []string{"pageSet", "body"} {
		if n := root.First(name); n != nil {
			c.walk(n, start)
		}
	}
	return c
}

func (c *checker) report(l Level, n *template.Node, code, format string, args ...any) {
	c.out = append(c.out, Finding{Level: l, ID: n.NearestID(), Line: n.Line, Col: n.Col, Code: code, Msg: fmt.Sprintf(format, args...)})
}

func (c *checker) dataRoot() (ctx, bool) {
	root := c.t.Root
	roots := c.m.Roots()
	dr, ok := root.Attr("dataRoot")
	if !ok {
		if len(roots) == 1 {
			return ctx{roots[0]}, true
		}
		c.report(Error, root, "PDX-TPL-402", "dataRoot is missing and the data schema has %d global elements", len(roots))
		return nil, false
	}
	name, ok := c.qname(dr, false)
	if !ok {
		c.report(Error, root, "PDX-TPL-403", "the prefix in dataRoot %q is not declared in namespaces", dr)
		return nil, false
	}
	for _, r := range roots {
		if r.Name == name {
			return ctx{r}, true
		}
	}
	c.report(Error, root, "PDX-TPL-404", "dataRoot %s is not a global element of the data schema", dr)
	return nil, false
}

// qname resolves a prefixed name. Without a prefix, no namespace applies
// in XPath.
func (c *checker) qname(s string, attr bool) (xml.Name, bool) {
	if i := strings.IndexByte(s, ':'); i >= 0 {
		uri, ok := c.ns[s[:i]]
		return xml.Name{Space: uri, Local: s[i+1:]}, ok
	}
	return xml.Name{Local: s}, true
}

func (c *checker) children(d *Decl) ([]*Decl, bool) {
	if k, ok := c.kids[d]; ok {
		return k, c.open[d]
	}
	k, open := c.m.Children(d)
	c.kids[d], c.open[d] = k, open
	return k, open
}

// walk checks the bindings below a template element in the context cur.
func (c *checker) walk(n *template.Node, cur ctx) {
	for _, ch := range n.Elements("") {
		c.elem(ch, cur)
	}
}

// elem checks a template element and its children in the context cur.
func (c *checker) elem(n *template.Node, cur ctx) {
	switch n.Name {
	case "subform":
		c.walk(n, c.subform(n, cur))
	case "field":
		c.value(n, "bind", cur, n.Get("format", ""))
	case "barcode":
		if _, ok := n.Attr("bind"); ok {
			c.value(n, "bind", cur, "")
		}
		for _, d := range n.Elements("data") {
			if _, ok := d.Attr("bind"); ok {
				c.value(d, "bind", cur, "")
			}
		}
	case "table":
		c.table(n, cur)
	case "textField", "checkBox", "radioGroup", "listBox", "comboBox":
		c.formField(n, cur)
	default:
		c.walk(n, cur)
	}
}

// formField checks a form field: the binding must yield a value and be
// writable back, choice fields need options.
func (c *checker) formField(n *template.Node, cur ctx) {
	expr := n.Get("bind", "")
	if _, _, ok := splitPath(strings.TrimSpace(expr)); !ok {
		c.report(Error, n, "PDX-TPL-405", "%s is not a simple path, the input could not be written back to the data", expr)
		return
	}
	c.value(n, "bind", cur, "")
	d := c.bound[n.ID()]
	if d == nil {
		return
	}
	switch n.Name {
	case "radioGroup", "listBox", "comboBox":
		if len(n.Elements("option")) == 0 && len(d.Enum) == 0 && !(n.Name == "comboBox" && n.Get("editable", "false") == "true") {
			c.report(Error, n, "PDX-TPL-406", "%s has neither option elements nor an enumeration in the data XSD, the field would have no choices", expr)
		}
		for _, o := range n.Elements("option") {
			if v := o.Get("value", ""); len(d.Enum) > 0 && !slices.Contains(d.Enum, v) {
				c.report(Error, o, "PDX-TPL-407", "option %q is not in the enumeration of %s (%s)", v, expr, strings.Join(d.Enum, ", "))
			}
		}
	case "textField":
		if v, ok := n.Attr("maxLength"); ok && d.MaxLength > 0 {
			if l, err := strconv.Atoi(v); err == nil && l > d.MaxLength {
				c.report(Warning, n, "PDX-TPL-408", "maxLength %d is larger than the maximum length %d of %s in the data XSD, longer input only fails when it is extracted", l, d.MaxLength, expr)
			}
		}
	case "checkBox":
		if d.Type != "" && d.Type != "boolean" && !hasAttrs(n, "onValue", "offValue") {
			c.report(Warning, n, "PDX-TPL-409", "%s has the type xs:%s, onValue and offValue should match this type", expr, d.Type)
		}
	}
}

func (c *checker) subform(n *template.Node, cur ctx) ctx {
	b, ok := n.Attr("bind")
	if !ok {
		return cur
	}
	r, ok := c.resolve(n, b, cur)
	if !ok {
		return nil
	}
	if r.max != 1 && n.Get("repeat", "false") != "true" {
		c.report(Error, n, "PDX-TPL-410", "%s can occur several times, but the subform does not repeat (repeat=\"true\" is missing)", b)
	}
	return r.path
}

func (c *checker) table(n *template.Node, cur ctx) {
	b := n.Get("bind", "")
	r, ok := c.resolve(n, b, cur)
	var item ctx
	if ok {
		item = r.path
		if r.max == 1 {
			c.report(Warning, n, "PDX-TPL-411", "%s occurs at most once, the table then has only one row", b)
		}
	}
	for _, sec := range n.Elements("") {
		switch sec.Name {
		case "header", "footer":
			c.section(sec, cur, item)
		case "rows":
			c.section(sec, item, item)
		case "group":
			if item != nil {
				c.value(sec, "by", item, "")
			}
			for _, s := range sec.Elements("") {
				c.section(s, item, item)
			}
		}
	}
}

// section checks rows of a table. Sums always refer to the data nodes of
// the table (item).
func (c *checker) section(s *template.Node, cur, item ctx) {
	var walk func(n *template.Node)
	walk = func(n *template.Node) {
		for _, ch := range n.Elements("") {
			switch ch.Name {
			case "carryOver", "subtotal", "total":
				if item != nil {
					c.sum(ch, item)
				}
			case "row", "cell":
				walk(ch)
			default:
				c.elem(ch, cur)
			}
		}
	}
	walk(s)
}

func (c *checker) sum(n *template.Node, item ctx) {
	of := n.Get("of", "")
	r, ok := c.resolve(n, of, item)
	if !ok {
		return
	}
	if r.max != 1 {
		c.report(Error, n, "PDX-TPL-412", "%s can occur several times per data node, a total needs one value", of)
	}
	if r.decl.Type != "" && !numeric[r.decl.Type] {
		c.report(Error, n, "PDX-TPL-413", "%s has the type xs:%s, only numbers can be totaled", of, r.decl.Type)
	} else if !r.decl.Simple {
		c.report(Error, n, "PDX-TPL-414", "%s has no text content, only numbers can be totaled", of)
	}
}

// value checks a binding that must yield a single value.
func (c *checker) value(n *template.Node, attr string, cur ctx, format string) {
	expr := n.Get(attr, "")
	r, ok := c.resolve(n, expr, cur)
	if !ok {
		return
	}
	if r.max != 1 {
		c.report(Error, n, "PDX-TPL-415", "%s can occur several times, only tables and subforms with repeat=\"true\" repeat", expr)
	}
	if !r.decl.Simple {
		c.report(Error, n, "PDX-TPL-416", "%s has no text content, only child elements", expr)
		return
	}
	if id := n.ID(); id != "" {
		c.bound[id] = r.decl
	}
	if format == "" {
		return
	}
	kind, ok := c.formats[format]
	if !ok || r.decl.Type == "" {
		return
	}
	switch kind {
	case "number":
		if !numeric[r.decl.Type] {
			c.report(Error, n, "PDX-TPL-417", "number format %s on %s of type xs:%s", format, expr, r.decl.Type)
		}
	case "date":
		if r.decl.Type != "date" {
			c.report(Error, n, "PDX-TPL-418", "date format %s on %s of type xs:%s, expected is xs:date", format, expr, r.decl.Type)
		}
	case "dateTime":
		if r.decl.Type != "dateTime" {
			c.report(Error, n, "PDX-TPL-419", "format %s on %s of type xs:%s, expected is xs:dateTime", format, expr, r.decl.Type)
		}
	}
}

// result is the result of a resolved path.
type result struct {
	path     ctx
	decl     *Decl
	min, max int
}

// resolve evaluates a path statically. Expressions that are not a simple
// path are not checked (ok is then false without a finding).
func (c *checker) resolve(n *template.Node, expr string, cur ctx) (result, bool) {
	if cur == nil {
		return result{}, false
	}
	steps, abs, ok := splitPath(strings.TrimSpace(expr))
	if !ok {
		return result{}, false
	}
	path := append(ctx(nil), cur...)
	if abs {
		path = ctx{}
	}
	lo, hi := 1, 1
	var last *Decl
	if len(path) > 0 {
		last = path[len(path)-1]
	}
	for _, st := range steps {
		switch st.kind {
		case stepSelf:
		case stepParent:
			if len(path) == 0 {
				c.report(Error, n, "PDX-TPL-420", "%s leads beyond the root of the data", expr)
				return result{}, false
			}
			path = path[:len(path)-1]
			if len(path) == 0 {
				last = nil
			} else {
				last = path[len(path)-1]
			}
		default:
			name, ok := c.qname(st.name, st.kind == stepAttr)
			if !ok {
				c.report(Error, n, "PDX-TPL-421", "the prefix in %s is not declared in namespaces", st.name)
				return result{}, false
			}
			var next *Decl
			if len(path) == 0 {
				// Step from the document node: only the root element.
				for _, r := range c.m.Roots() {
					if r.Name == name && !st.attr() {
						next = r
					}
				}
			} else {
				kids, open := c.children(last)
				for _, k := range kids {
					if k.Name == name && k.Attr == st.attr() {
						next = k
						break
					}
				}
				if next == nil && open {
					return result{}, false
				}
			}
			if next == nil {
				where := "the root"
				if last != nil {
					where = display(last.Name, c.ns)
				}
				what := "element"
				if st.attr() {
					what = "attribute"
				}
				c.report(Error, n, "PDX-TPL-422", "%s: there is no %s %s under %s", expr, what, st.name, where)
				return result{}, false
			}
			lo, hi = lo*next.Min, mulMax(hi, next.Max)
			path = append(path, next)
			last = next
		}
		switch st.pred {
		case predIndex:
			if hi != 0 {
				hi = 1
			}
			lo = 0
		case predFilter:
			lo = 0
		}
	}
	if last == nil {
		return result{}, false
	}
	return result{path: path, decl: last, min: lo, max: hi}, true
}

// display writes a name with the prefix of the template, with several
// prefixes for the same namespace with the alphabetically first one.
func display(n xml.Name, ns map[string]string) string {
	best := ""
	for p, uri := range ns {
		if uri == n.Space && n.Space != "" && (best == "" || p < best) {
			best = p
		}
	}
	if best == "" {
		return n.Local
	}
	return best + ":" + n.Local
}

func hasAttrs(n *template.Node, names ...string) bool {
	for _, a := range names {
		if _, ok := n.Attr(a); !ok {
			return false
		}
	}
	return true
}
