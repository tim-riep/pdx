package props

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/tim-riep/pdx/fo/tree"
	"github.com/tim-riep/pdx/hyph"
)

// support describes how far pdx implements a property of XSL 1.1.
type support struct {
	// any means that every valid value has its effect. The layout reports
	// invalid values itself.
	any bool
	// values are the values that have their effect or need none, such as
	// the initial value. A zero length matches every zero length.
	values []string
	// on limits the support to these elements, elsewhere only values count.
	on []string
}

var full = support{any: true}

// sized are the elements with width, tall those with height, positioned those
// with top, left and so on.
var (
	sized      = []string{"block-container", "table", "table-cell"}
	tall       = []string{"block-container", "table-row", "table-cell"}
	positioned = []string{"block-container"}
)

// shiftable are the elements with baseline-shift.
var shiftable = func() (out []string) {
	for n := range inlineElements {
		out = append(out, n)
	}
	return out
}()

func only(values ...string) support { return support{values: values} }

func onlyOn(elements []string, values ...string) support {
	return support{any: true, on: elements, values: values}
}

// noEffect lists properties that cannot change a printed page: aural
// properties, interactive ones without counterpart in PDF and hints that
// allow every behavior (XSL 1.1 7.7, 7.23 and others).
var noEffect = strings.Fields(`
	azimuth cue cue-after cue-before elevation pause pause-after pause-before pitch pitch-range play-during
	richness speak speak-header speak-numeral speak-punctuation speech-rate stress voice-family volume
	source-document content-type internal-id rendering-intent color-profile-name
	intrusion-displace media-usage target-processing-context target-presentation-context target-stylesheet
	auto-restore background-attachment background-position background-position-horizontal
	background-position-vertical background-repeat caption-side scaling-method script
	font-selection-strategy hyphenation-ladder-count treat-as-word-space version`)

// supported holds all properties of XSL 1.1. Compound properties are
// listed by their base name, components with their own rule separately.
var supported = map[string]support{
	// Fonts and text.
	"font-family": full, "font-size": full, "font-weight": full, "font-style": full, "line-height": full,
	"color": full, "text-align": full, "text-align-last": full, "text-indent": full, "last-line-end-indent": full,
	"language": full, "country": full, "xml:lang": full, "hyphenate": full, "hyphenation-character": full,
	"hyphenation-push-character-count": full, "hyphenation-remain-character-count": full, "widows": full, "orphans": full,
	"font":                         only(),
	"font-variant":                 only("normal"),
	"font-stretch":                 only("normal"),
	"font-size-adjust":             only("none"),
	"hyphenation-keep":             only("auto"),
	"letter-spacing":               full,
	"word-spacing":                 full,
	"text-decoration":              full,
	"text-transform":               full,
	"text-shadow":                  only("none"),
	"baseline-shift":               onlyOn(shiftable, "baseline", "0"),
	"vertical-align":               onlyOn(shiftable, "baseline"),
	"alignment-baseline":           only("auto", "baseline"),
	"alignment-adjust":             only("auto", "baseline"),
	"dominant-baseline":            only("auto"),
	"text-altitude":                only("use-font-metrics"),
	"text-depth":                   only("use-font-metrics"),
	"line-stacking-strategy":       only("max-height"),
	"line-height-shift-adjustment": only("consider-shifts"),
	"linefeed-treatment":           only("treat-as-space", "preserve"),
	"white-space":                  only("normal"),
	"white-space-collapse":         only("true"),
	"white-space-treatment":        only("ignore-if-surrounding-linefeed"),
	"suppress-at-line-break":       only("auto"),
	"wrap-option":                  only("wrap"),
	"direction":                    only("ltr"),
	"unicode-bidi":                 only("normal"),
	"glyph-orientation-horizontal": only("0deg", "0"),
	"glyph-orientation-vertical":   only("auto", "0deg", "0"),
	"score-spaces":                 only("true"),
	"writing-mode":                 only("lr-tb", "lr"),
	"reference-orientation":        only("0"),

	// Boxes.
	"margin": full, "margin-top": full, "margin-bottom": full, "margin-left": full, "margin-right": full,
	"start-indent": full, "end-indent": full, "space-before": full, "space-after": full,
	"space-start": only("0"), "space-end": only("0"),
	"padding": full, "border": full, "border-width": full, "border-style": full, "border-color": full,
	"background-color": full,
	"background":       only("none", "transparent"),
	"background-image": only("none"),
	"visibility":       only("visible"),
	"clip":             only("auto"),
	"z-index":          only("auto", "0"),
	"overflow":         onlyOn([]string{"block-container"}, "visible", "auto"),
	"width":            onlyOn(sized, "auto", "100%"), "height": onlyOn(tall, "auto"),
	"inline-progression-dimension": onlyOn(sized, "auto", "100%"), "block-progression-dimension": onlyOn(tall, "auto"),
	"min-width": only("auto", "0"), "min-height": only("auto", "0"), "max-width": only("none"), "max-height": only("none"),
	"position": onlyOn(positioned, "static"), "absolute-position": onlyOn(positioned, "auto"),
	"top": onlyOn(positioned, "auto"), "left": onlyOn(positioned, "auto"), "right": onlyOn(positioned, "auto"), "bottom": onlyOn(positioned, "auto"),
	"relative-position": only("static"),
	"display-align":     full,
	"relative-align":    only("before"),
	"clear":             only("none"),
	"float":             only("none"),

	// Breaks and keeps.
	"break-before": full, "break-after": full, "page-break-before": full, "page-break-after": full, "page-break-inside": full,
	"keep-together": full, "keep-with-next": full, "keep-with-previous": full,
	"span":         onlyOn([]string{"block", "block-container", "table", "list-block"}, "none"),
	"column-count": full,
	"column-gap":   full,

	// Pages.
	"master-name": full, "master-reference": full, "page-width": full, "page-height": full, "extent": full,
	"region-name": full, "flow-name": full, "initial-page-number": full, "force-page-count": full, "format": full,
	"maximum-repeats": full, "page-position": full, "odd-or-even": full, "blank-or-not-blank": full,
	"precedence":             onlyOn([]string{"region-before", "region-after"}, "false"),
	"grouping-separator":     only(),
	"grouping-size":          only(),
	"letter-value":           only("auto"),
	"region-name-reference":  only(),
	"flow-map-name":          only(),
	"flow-map-reference":     only(),
	"flow-name-reference":    only(),
	"page-citation-strategy": only("all", "normal"),
	"page-number-treatment":  only("no-link"),
	"index-class":            only(),
	"index-key":              only(),
	"ref-index-key":          only(),
	"merge-ranges-across-index-key-references": only("merge"),
	"merge-sequential-page-numbers":            only("merge"),
	"merge-pages-across-index-key-references":  only("merge"),
	"change-bar-class":                         only(),
	"change-bar-color":                         only(),
	"change-bar-offset":                        only(),
	"change-bar-placement":                     only(),
	"change-bar-style":                         only("none"),
	"change-bar-width":                         only(),
	"marker-class-name":                        full,
	"retrieve-class-name":                      full,
	"retrieve-position":                        full,
	"retrieve-boundary":                        full,
	"retrieve-position-within-table":           full,
	"retrieve-boundary-within-table":           full,

	// Tables and lists.
	"table-layout": only("fixed"), "table-omit-header-at-break": only("true", "false"),
	"table-omit-footer-at-break": only("true", "false"),
	"border-collapse":            only("collapse", "separate"), "border-separation": full, "border-spacing": full,
	"empty-cells": only("show"), "starts-row": only("true", "false"), "ends-row": only("true", "false"),
	"column-number": full, "column-width": full, "number-columns-repeated": full, "number-columns-spanned": full,
	"number-rows-spanned": full, "provisional-distance-between-starts": full, "provisional-label-separation": full,

	// Inline objects and links.
	"src": full, "content-width": full, "content-height": full, "scaling": only("uniform", "non-uniform"),
	"leader-length": full, "leader-pattern": only("space", "rule", "dots"), "leader-pattern-width": full,
	"leader-alignment": only("none"), "rule-style": full, "rule-thickness": full,
	"character": only(), "ref-id": full, "id": full, "role": full,
	"internal-destination": full, "external-destination": full, "show-destination": only("replace"),
	"indicate-destination": only("false"), "destination-placement-offset": only("0"),
	"starting-state": only("show", "hide"),
	"case-name":      only(), "case-title": only(), "switch-to": only(), "active-state": only(),
}

func init() {
	for _, p := range noEffect {
		supported[p] = full
	}
	for _, side := range []string{"top", "bottom", "left", "right", "before", "after", "start", "end"} {
		supported["padding-"+side] = full
		supported["border-"+side] = full
		for _, k := range []string{"width", "style", "color"} {
			supported["border-"+side+"-"+k] = full
		}
		// The precedence of borders only matters for
		// border-collapse="collapse-with-precedence".
		supported["border-"+side+"-precedence"] = full
	}
}

// components holds the rules for components whose support differs from the
// base property.
var components = map[string]support{
	"keep-together.within-line":      only("auto"),
	"keep-with-next.within-line":     only("auto"),
	"keep-with-previous.within-line": only("auto"),
	"space-after.conditionality":     only("discard"),
}

// knownComponents names the components that exist, see XSL 1.1 5.11.
var knownComponents = map[string]bool{
	"minimum": true, "optimum": true, "maximum": true, "length": true, "conditionality": true, "precedence": true,
	"within-line": true, "within-column": true, "within-page": true,
	"block-progression-direction": true, "inline-progression-direction": true,
}

// Supported reports whether a property value on an element has its effect
// in pdx. known is false if XSL 1.1 has no such property.
func Supported(element, name, value string) (ok, known bool) {
	base, comp, _ := strings.Cut(name, ".")
	s, known := supported[base]
	if !known || comp != "" && !knownComponents[comp] {
		return false, false
	}
	if c, special := components[name]; special {
		s = c
	} else if comp == "conditionality" && base != "space-before" {
		s = only("discard")
	}
	if base == "vertical-align" && !IsShift(value) {
		return false, true
	}
	if element == "table-column" && (strings.HasPrefix(base, "background") || strings.HasPrefix(base, "border") || strings.HasPrefix(base, "padding")) {
		s = only("none", "transparent", "0", "separate", "collapse")
	}
	if s.any && (s.on == nil || contains(s.on, element)) {
		return true, true
	}
	v := strings.TrimSpace(value)
	if contains(s.values, v) {
		return true, true
	}
	return contains(s.values, "0") && isZero(v), true
}

// inFlow reports whether a block stands directly in a flow, only there it can
// span the columns (XSL 1.1 7.21.4).
func inFlow(n *tree.Node) bool { return n.Parent != nil && tree.Context(n.Parent).IsFO("flow") }

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// isZero reports whether v is zero with or without unit.
func isZero(v string) bool {
	num := strings.TrimRight(v, "abcdefghijklmnopqrstuvwxyz%")
	f, err := strconv.ParseFloat(num, 64)
	return err == nil && f == 0
}

// Check returns everything in the document that has no effect: properties
// that XSL-FO does not know, properties and values that pdx does not
// implement, and elements and attributes of foreign namespaces. Equal
// findings are reported once with the position of the first one.
func Check(root *tree.Node) tree.Warnings {
	type entry struct {
		w     *tree.Error
		count int
	}
	found := map[string]*entry{}
	var order []*entry
	add := func(n *tree.Node, code, format string, args ...any) {
		w := tree.Errorf(n, code, format, args...).(*tree.Error)
		if e, ok := found[w.Msg]; ok {
			e.count++
			return
		}
		e := &entry{w: w, count: 1}
		found[w.Msg] = e
		order = append(order, e)
	}
	var walk func(n *tree.Node, lang string, hyphenate bool)
	walk = func(n *tree.Node, lang string, hyphenate bool) {
		if n.Kind != tree.Element || n.Space != tree.NSFO {
			return
		}
		names := make([]string, 0, len(n.Attrs))
		for a := range n.Attrs {
			names = append(names, a)
		}
		sort.Strings(names)
		for _, a := range names {
			v := n.Attrs[a]
			if ns, local, ok := strings.Cut(strings.TrimPrefix(a, "{"), "}"); ok {
				if ns != tree.NSPDX {
					add(n, "PDX-FO-404", "the attribute %s of the namespace %s has no effect", local, ns)
				}
				continue
			}
			ok, known := Supported(n.Name, a, v)
			switch {
			case !known:
				add(n, "PDX-FO-401", "fo:%s: XSL-FO has no property %s", n.Name, a)
			case !ok, a == "span" && strings.TrimSpace(v) == "all" && !inFlow(n):
				add(n, "PDX-FO-402", "%s=%q is not supported on fo:%s and has no effect", a, v, n.Name)
			}
		}
		for _, f := range n.Ignored {
			add(f, "PDX-FO-403", "the element %s of the namespace %s has no effect here", f.Name, f.Space)
		}
		lang = Language(n, lang)
		if v, ok := n.Attr("hyphenate"); ok {
			hyphenate = v == "true"
		}
		for _, c := range n.Children {
			if hyphenate && c.Kind == tree.Text && strings.TrimSpace(c.Data) != "" {
				hyphenate = false // reported once per element
				if _, ok, _ := hyph.ForLanguage(lang); lang == "" {
					add(n, "PDX-FO-407", "hyphenate=\"true\" has no effect without a language")
				} else if !ok {
					add(n, "PDX-FO-406", "hyphenate=\"true\" has no effect, there is no hyphenation for the language %q", lang)
				} else {
					hyphenate = true
				}
			}
			walk(c, lang, hyphenate)
		}
	}
	walk(root, "", false)
	var out tree.Warnings
	for _, e := range order {
		if e.count > 1 {
			e.w.Msg += fmt.Sprintf(" (%d times)", e.count)
		}
		out = append(out, e.w)
	}
	return out
}

// Language returns the language of an element, parent is that of the element
// around it.
func Language(n *tree.Node, parent string) string {
	if v, ok := n.Attr("xml:lang"); ok {
		return v
	}
	if v, ok := n.Attr("language"); ok {
		if c, ok := n.Attr("country"); ok && c != "" {
			v += "-" + strings.ToUpper(c)
		}
		return v
	}
	return parent
}
