package render

import (
	"errors"
	"reflect"
	"testing"

	"github.com/tim-riep/pdx/areatree"
)

// TestCheckAllErrors requires all findings of the pre-check at once, each
// with template ID.
func TestCheckAllErrors(t *testing.T) {
	block := func(id, src, role string, kids ...areatree.Area) *areatree.Container {
		return &areatree.Container{Kind: areatree.KindBlock, ID: id, Source: src, Role: role, Children: kids}
	}
	cell := func(id, src string) *areatree.Container {
		c := block(id, src, "")
		c.Tag = &areatree.Tag{Row: 1, Section: "body"}
		return c
	}
	doc := &areatree.Document{
		Pages: []*areatree.Page{{
			Number: 1, Width: areatree.Points(595), Height: areatree.Points(842),
			Areas: []areatree.Area{
				block("titel", "fo:block@1:1", "H2"),
				block("logo-box", "fo:block@2:1", "", &areatree.Image{ID: "logo"}),
				block("unter", "fo:block@3:1", "H4"),
				block("tabelle", "fo:table@4:1", "", cell("z1", "fo:table-cell@5:1")),
				&areatree.Container{Kind: areatree.KindRegion, ID: "kopf", Source: "fo:region-before@6:1",
					Tag:      &areatree.Tag{Static: true},
					Children: []areatree.Area{&areatree.Link{URI: "https://example.org/"}}},
			},
		}},
	}
	// Empty blocks disappear from the tree, so they get text.
	for _, a := range doc.Pages[0].Areas[:4] {
		c := a.(*areatree.Container)
		if c.ID != "logo-box" {
			target := c
			if c.ID == "tabelle" {
				target = c.Children[0].(*areatree.Container)
			}
			target.Children = append(target.Children, &areatree.GlyphRun{})
		}
	}
	_, err := Render(doc, Options{Profile: lookup(t, "pdfa-3a,pdfua-1"), CreationDate: testDate})
	var ce CheckErrors
	if !errors.As(err, &ce) {
		t.Fatalf("keine Befunde der Vorprüfung: %v", err)
	}
	var got []string
	for _, e := range ce {
		got = append(got, e.Error())
	}
	want := []string{
		"PDX-CONF-201: the document title is missing (template/@title or fo:declarations), ISO 14289-1 7.1 requires dc:title",
		"PDX-CONF-202: the document language is missing (template/@lang or xml:lang on fo:root), ISO 14289-1 7.2, ISO 19005-3 6.7",
		"[titel] PDX-CONF-204: the first heading is H2 instead of H1, ISO 14289-1 7.4.2",
		"[logo] PDX-CONF-203: figure without alternative text (alt or altBind), ISO 14289-1 7.3, ISO 19005-3 6.7",
		"[unter] PDX-CONF-205: heading H4 follows H2, level H3 is missing, ISO 14289-1 7.4.2",
		"[tabelle] PDX-CONF-206: table without header cells (header section or scope on cells), ISO 14289-1 7.5",
		"[kopf] PDX-CONF-210: link in header, footer or artifact, ISO 14289-1 7.18.1 requires every annotation in the structure tree",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Befunde:\n%q\nerwartet:\n%q", got, want)
	}

	// PDF/A-3a alone requires language and alternative texts, not the
	// rules of PDF/UA.
	_, err = Render(doc, Options{Profile: lookup(t, "pdfa-3a"), CreationDate: testDate})
	if !errors.As(err, &ce) || len(ce) != 2 {
		t.Errorf("PDF/A-3a: %v", err)
	}
	// Without an accessibility claim there is no pre-check. The
	// image without data only fails when writing.
	_, err = Render(doc, Options{Profile: pdfa3b(t), CreationDate: testDate, Tagged: true})
	if errors.As(err, &ce) {
		t.Errorf("Vorprüfung ohne Anspruch: %v", err)
	}
}

func TestListNumbering(t *testing.T) {
	for _, c := range []struct {
		labels string
		pdf2   bool
		want   string
	}{
		{"1.2.3.", false, "Decimal"}, {"a)b)", true, "LowerAlpha"}, {"A.B.", false, "UpperAlpha"},
		{"••", false, "Disc"}, {"––", true, "Unordered"},
	} {
		if got := listNumbering(c.labels, c.pdf2); got != c.want {
			t.Errorf("%q: %s statt %s", c.labels, got, c.want)
		}
	}
}
