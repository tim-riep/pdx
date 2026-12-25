package layout

import (
	"sort"
	"strings"

	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/fo/props"
	"github.com/tim-riep/pdx/fo/tree"
	"github.com/tim-riep/pdx/image"
)

const nsSVG = "http://www.w3.org/2000/svg"

// inlineSVG takes a drawing in fo:instream-foreign-object like the same
// drawing from a file.
func (pa *paragraph) inlineSVG(n, s *tree.Node, p *props.Computed, avail areatree.Length) error {
	var b strings.Builder
	writeXML(&b, s, true)
	im, err := image.Load([]byte(b.String()))
	if err != nil {
		return tree.Errorf(s, "PDX-FO-313", "%v", err)
	}
	id, im := pa.g.e.addImage(im)
	pa.g.e.warnVector(s, "svg:svg", im)
	return pa.placeImage(n, p, id, im, avail)
}

var xmlEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\n", "&#10;", "\t", "&#9;", "\r", "&#13;")

// writeXML writes the SVG part of a tree. Content of other namespaces has no
// effect in a drawing.
func writeXML(b *strings.Builder, n *tree.Node, root bool) {
	if n.Kind == tree.Text {
		b.WriteString(xmlEscape.Replace(n.Data))
		return
	}
	if n.Space != nsSVG {
		return
	}
	b.WriteString("<" + n.Name)
	if root {
		b.WriteString(` xmlns="` + nsSVG + `"`)
	}
	names := make([]string, 0, len(n.Attrs))
	for a := range n.Attrs {
		names = append(names, a)
	}
	sort.Strings(names)
	for _, a := range names {
		name := a
		if name == "{http://www.w3.org/1999/xlink}href" {
			if _, ok := n.Attrs["href"]; ok {
				continue
			}
			name = "href"
		}
		if strings.ContainsAny(name, "{:") {
			continue
		}
		b.WriteString(" " + name + `="` + xmlEscape.Replace(n.Attrs[a]) + `"`)
	}
	b.WriteString(">")
	for _, c := range n.Children {
		writeXML(b, c, false)
	}
	b.WriteString("</" + n.Name + ">")
}
