// Package tree reads XSL-FO into a node tree with line and
// column information. It checks that only elements of the supported subset
// occur and reports everything else with position instead of silently
// skipping it.
//
// Elements of foreign namespaces in fo:declarations are kept so that
// the layout can read the pdx extensions (namespace NSPDX). Other
// foreign elements are ignored, as XSL 1.1 allows, and recorded in
// Node.Ignored.
package tree

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tim-riep/pdx/msg"
	"golang.org/x/text/encoding/charmap"
)

const (
	// NSFO is the XSL-FO namespace.
	NSFO = "http://www.w3.org/1999/XSL/Format"
	// NSPDX is the pdx extension namespace for XSL-FO.
	NSPDX = "https://github.com/tim-riep/pdx/ns/fo/1"
	// NSPDXLegacy is the namespace up to pdx 0.1.0. The parser reads it as
	// NSPDX.
	NSPDXLegacy = "https://pdx.example/ns/pdx/1.0"
	// NSXML is the XML namespace for xml:lang.
	NSXML = "http://www.w3.org/XML/1998/namespace"
)

// Kind distinguishes elements and text.
type Kind uint8

const (
	// Element is an element node.
	Element Kind = iota
	// Text is a text node.
	Text
)

// Node is a node of the FO tree.
type Node struct {
	Kind Kind
	// Space is the namespace, Name the local name, such as NSFO and "block".
	Space, Name string
	// Attrs holds attributes without namespace under their name, xml:lang as
	// "xml:lang" and attributes of foreign namespaces as "{ns}name".
	Attrs    map[string]string
	Children []*Node
	Parent   *Node
	// Data is the content of a text node.
	Data string
	// Line and Col give the position in the source (from 1).
	Line, Col int
	// Ignored holds child elements of foreign namespaces in places where
	// they have no effect, without their content.
	Ignored []*Node
}

// Pos returns the position as "line:column".
func (n *Node) Pos() string { return fmt.Sprintf("%d:%d", n.Line, n.Col) }

// Is checks namespace and local name.
func (n *Node) Is(space, name string) bool {
	return n.Kind == Element && n.Space == space && n.Name == name
}

// IsFO checks for an FO element with this name.
func (n *Node) IsFO(name string) bool { return n.Is(NSFO, name) }

// Attr returns an attribute and whether it is set.
func (n *Node) Attr(name string) (string, bool) {
	v, ok := n.Attrs[name]
	return v, ok
}

// TemplateID returns the ID of the template element (pdx:id) of the node or
// its nearest ancestor. Empty if the FO does not come from a template.
func (n *Node) TemplateID() string {
	for m := n; m != nil; m = m.Parent {
		if m.Kind == Element {
			if v := m.Attrs["{"+NSPDX+"}id"]; v != "" {
				return v
			}
		}
	}
	return ""
}

// Label describes the node for error messages, such as "fo:block@12:5".
func (n *Node) Label() string {
	prefix := "{" + n.Space + "}"
	switch n.Space {
	case NSFO:
		prefix = "fo:"
	case NSPDX:
		prefix = "pdx:"
	}
	return prefix + n.Name + "@" + n.Pos()
}

// Error is an error with position in the source.
type Error struct {
	Line, Col int
	Code      string
	Msg       string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%d:%d: %s", e.Line, e.Col, msg.Join(e.Code, e.Msg))
}

// MessageCode implements msg.Coded.
func (e *Error) MessageCode() string { return e.Code }

// MessageText implements msg.Coded.
func (e *Error) MessageText() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Col, e.Msg) }

// Warnings are findings that do not prevent typesetting. As an error (with
// pdx.Options.FailOnWarnings) they are printed one per line.
type Warnings []*Error

func (w Warnings) Error() string {
	lines := make([]string, len(w))
	for i, e := range w {
		lines[i] = e.Error()
	}
	return strings.Join(lines, "\n")
}

// Unwrap returns the first finding, so that errors.As finds a position.
func (w Warnings) Unwrap() error {
	if len(w) == 0 {
		return nil
	}
	return w[0]
}

// Errorf builds an error with a message code at the position of a node. The
// code of a wrapped error takes precedence, see msg.Errorf.
func Errorf(n *Node, code, format string, args ...any) error {
	code, text := msg.Format(code, format, args...)
	return &Error{Line: n.Line, Col: n.Col, Code: code, Msg: text}
}

// checkDirection refuses text from right to left. Ignoring the property would
// set the text in the wrong order.
func checkDirection(n *Node) error {
	for _, a := range [][2]string{{"writing-mode", "rl"}, {"direction", "rtl"}} {
		if v, ok := n.Attr(a[0]); ok && strings.HasPrefix(strings.TrimSpace(v), a[1]) {
			return Errorf(n, "PDX-FO-113", "%s=%q: text from right to left is not supported", a[0], v)
		}
	}
	return nil
}

// Elements of the supported subset and their allowed FO children. "#text"
// allows text, "#block" all block elements, "#inline" all inline elements.
var allowed = map[string][]string{
	"root":                                {"layout-master-set", "declarations", "bookmark-tree", "page-sequence"},
	"bookmark-tree":                       {"bookmark"},
	"bookmark":                            {"bookmark-title", "bookmark"},
	"bookmark-title":                      {"#text"},
	"leader":                              {"#inline", "#text"},
	"basic-link":                          {"#inline", "#text"},
	"instream-foreign-object":             {},
	"layout-master-set":                   {"simple-page-master", "page-sequence-master"},
	"page-sequence-master":                {"single-page-master-reference", "repeatable-page-master-reference", "repeatable-page-master-alternatives"},
	"single-page-master-reference":        {},
	"repeatable-page-master-reference":    {},
	"repeatable-page-master-alternatives": {"conditional-page-master-reference"},
	"conditional-page-master-reference":   {},
	"declarations":                        {},
	"simple-page-master":                  {"region-body", "region-before", "region-after", "region-start", "region-end"},
	"region-body":                         {},
	"region-before":                       {},
	"region-after":                        {},
	"region-start":                        {},
	"region-end":                          {},
	"page-sequence":                       {"flow", "static-content"},
	"flow":                                {"#block"},
	"static-content":                      {"#block"},
	"block":                               {"#block", "#inline", "#text"},
	"block-container":                     {"#block"},
	"inline":                              {"#inline", "#text"},
	"external-graphic":                    {},
	"wrapper":                             {}, // the content of its parent, see context
	"footnote":                            {"inline", "footnote-body"},
	"footnote-body":                       {"#block"},
	"table":                               {"table-column", "table-header", "table-footer", "table-body"},
	"table-column":                        {},
	"table-header":                        {"table-row", "table-cell"},
	"table-footer":                        {"table-row", "table-cell"},
	"table-body":                          {"table-row", "table-cell"},
	"table-row":                           {"table-cell"},
	"table-cell":                          {"#block"},
	"list-block":                          {"list-item"},
	"list-item":                           {"list-item-label", "list-item-body"},
	"list-item-label":                     {"#block"},
	"list-item-body":                      {"#block"},
	"marker":                              {"#block", "#inline", "#text"},
	"retrieve-marker":                     {},
	"retrieve-table-marker":               {},
	"page-number":                         {},
	"page-number-citation":                {},
	"page-number-citation-last":           {},
}

var blockLevel = map[string]bool{"wrapper": true, "block": true, "block-container": true, "table": true, "list-block": true,
	"retrieve-marker": true, "retrieve-table-marker": true}
var inlineLevel = map[string]bool{"wrapper": true, "footnote": true, "inline": true, "external-graphic": true, "page-number": true,
	"page-number-citation": true, "page-number-citation-last": true,
	"retrieve-marker": true, "retrieve-table-marker": true, "leader": true, "basic-link": true, "instream-foreign-object": true}

// markerParents may have fo:marker as children.
var markerParents = map[string]bool{"block": true, "block-container": true, "inline": true, "table-row": true,
	"table-cell": true, "list-item": true, "list-item-label": true, "list-item-body": true, "wrapper": true}

// Limits protect against degenerate input.
const (
	maxDepth = 256
	maxNodes = 1_000_000
)

// Parse reads an FO document.
func Parse(r io.Reader) (*Node, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return ParseBytes(data)
}

// ParseBytes reads an FO document from bytes.
func ParseBytes(data []byte) (*Node, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	dec.CharsetReader = charsetReader
	var root *Node
	var stack []*Node
	nodes := 0
	// ignoreDepth > 0 means: inside an ignored foreign element.
	ignoreDepth := 0
	for {
		line, col := dec.InputPos()
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, &Error{Line: line, Col: col, Code: "PDX-FO-101", Msg: "XML not well-formed: " + xmlMsg(err)}
		}
		nodes++
		if nodes > maxNodes {
			return nil, &Error{Line: line, Col: col, Code: "PDX-FO-102", Msg: "the document has too many nodes"}
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if ignoreDepth > 0 {
				ignoreDepth++
				continue
			}
			space := t.Name.Space
			if space == NSPDXLegacy {
				space = NSPDX
			}
			n := &Node{Kind: Element, Space: space, Name: t.Name.Local, Attrs: map[string]string{}, Line: line, Col: col}
			for _, a := range t.Attr {
				switch {
				case a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns"):
				case a.Name.Space == "":
					n.Attrs[a.Name.Local] = a.Value
				case a.Name.Space == NSXML || a.Name.Space == "xml":
					// xml:space, xml:id and xml:base have no meaning in XSL-FO.
					if a.Name.Local == "lang" {
						n.Attrs["xml:lang"] = a.Value
					}
				default:
					ns := a.Name.Space
					if ns == NSPDXLegacy {
						ns = NSPDX
					}
					n.Attrs["{"+ns+"}"+a.Name.Local] = a.Value
				}
			}
			if len(stack) == 0 {
				if root != nil {
					return nil, Errorf(n, "PDX-FO-103", "more than one root element")
				}
				if !n.IsFO("root") {
					return nil, Errorf(n, "PDX-FO-104", "the root element must be fo:root, found %s", t.Name.Local)
				}
				root = n
				stack = append(stack, n)
				continue
			}
			parent := stack[len(stack)-1]
			if len(stack) >= maxDepth {
				return nil, Errorf(n, "PDX-FO-105", "nested deeper than %d levels", maxDepth)
			}
			if n.Space == NSFO {
				if err := checkDirection(n); err != nil {
					return nil, err
				}
			}
			if n.Space != NSFO {
				// Foreign elements: keep in fo:declarations, else ignore.
				if parent.IsFO("declarations") || parent.IsFO("instream-foreign-object") || (parent.Space != NSFO && parent.Space != "") {
					n.Parent = parent
					parent.Children = append(parent.Children, n)
					stack = append(stack, n)
				} else {
					parent.Ignored = append(parent.Ignored, n)
					ignoreDepth = 1
				}
				continue
			}
			if parent.Space != NSFO {
				return nil, Errorf(n, "PDX-FO-106", "fo:%s must not be inside a foreign element", n.Name)
			}
			if err := checkChild(parent, n); err != nil {
				return nil, err
			}
			n.Parent = parent
			parent.Children = append(parent.Children, n)
			stack = append(stack, n)
		case xml.EndElement:
			if ignoreDepth > 0 {
				ignoreDepth--
				continue
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if ignoreDepth > 0 || len(stack) == 0 {
				continue
			}
			parent := stack[len(stack)-1]
			s := string(t)
			if parent.Space != NSFO {
				// Text in extension elements is kept.
				parent.Children = append(parent.Children, &Node{Kind: Text, Data: s, Parent: parent, Line: line, Col: col})
				continue
			}
			if ctx := Context(parent); !acceptsText(ctx.Name) {
				if strings.TrimSpace(s) != "" {
					return nil, &Error{Line: line, Col: col, Code: "PDX-FO-107", Msg: fmt.Sprintf("fo:%s must not contain text", ctx.Name)}
				}
				continue
			}
			if k := len(parent.Children); k > 0 && parent.Children[k-1].Kind == Text {
				parent.Children[k-1].Data += s
				continue
			}
			parent.Children = append(parent.Children, &Node{Kind: Text, Data: s, Parent: parent, Line: line, Col: col})
		}
	}
	if root == nil {
		return nil, &Error{Line: 1, Col: 1, Code: "PDX-FO-108", Msg: "the document is empty"}
	}
	resolveInherit(root)
	return root, nil
}

// charsetReader reads documents in ISO-8859-1 and windows-1252. UTF-8 and
// UTF-16 are detected by encoding/xml itself, XML requires no other encodings.
func charsetReader(label string, in io.Reader) (io.Reader, error) {
	switch strings.ToLower(label) {
	case "iso-8859-1", "latin1", "iso_8859-1", "l1":
		return charmap.ISO8859_1.NewDecoder().Reader(in), nil
	case "windows-1252", "cp1252":
		return charmap.Windows1252.NewDecoder().Reader(in), nil
	case "us-ascii", "ascii":
		return in, nil
	}
	return nil, msg.Errorf("PDX-FO-109", "character encoding %q is not supported, allowed are UTF-8, UTF-16, ISO-8859-1 and windows-1252", label)
}

// resolveInherit replaces the value inherit, which XSL 1.1 5.1.4 allows for
// every property, with the value of the same attribute on the nearest
// ancestor. If no ancestor has the attribute, it is dropped and the initial
// value applies.
func resolveInherit(n *Node) {
	for name, v := range n.Attrs {
		if strings.TrimSpace(v) != "inherit" {
			continue
		}
		// Margins and padding can have percentages. There inherit takes
		// the computed value, fo/props resolves that.
		if strings.HasPrefix(name, "margin") || strings.HasPrefix(name, "padding") {
			continue
		}
		delete(n.Attrs, name)
		for p := n.Parent; p != nil; p = p.Parent {
			if pv, ok := p.Attrs[name]; ok {
				n.Attrs[name] = pv
				break
			}
			// Compound properties such as space-after can only appear on the
			// ancestor as components (space-after.optimum).
			found := false
			for pn, pv := range p.Attrs {
				if strings.HasPrefix(pn, name+".") {
					if _, own := n.Attrs[pn]; !own {
						n.Attrs[pn] = pv
					}
					found = true
				}
			}
			if found {
				break
			}
		}
	}
	for _, c := range n.Children {
		if c.Kind == Element {
			resolveInherit(c)
		}
	}
}

// Context returns the element whose content model applies to the children of
// n: n itself or, for an fo:wrapper, its nearest ancestor that is none.
func Context(n *Node) *Node {
	for n.IsFO("wrapper") && n.Parent != nil {
		n = n.Parent
	}
	return n
}

func acceptsText(name string) bool {
	for _, c := range allowed[name] {
		if c == "#text" {
			return true
		}
	}
	return false
}

func checkChild(parent, n *Node) error {
	if n.Name == "marker" {
		if markerParents[parent.Name] {
			return nil
		}
		return Errorf(n, "PDX-FO-110", "fo:marker is not allowed in fo:%s", parent.Name)
	}
	parent = Context(parent)
	if _, known := allowed[n.Name]; !known {
		return Errorf(n, "PDX-FO-111", "fo:%s is not supported", n.Name)
	}
	for _, c := range allowed[parent.Name] {
		switch {
		case c == n.Name:
			return nil
		case c == "#block" && blockLevel[n.Name]:
			return nil
		case c == "#inline" && inlineLevel[n.Name]:
			return nil
		}
	}
	return Errorf(n, "PDX-FO-112", "fo:%s is not allowed in fo:%s", n.Name, parent.Name)
}

func xmlMsg(err error) string {
	var se *xml.SyntaxError
	if errors.As(err, &se) {
		return se.Msg
	}
	return err.Error()
}
