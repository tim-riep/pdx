package layout

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/fo/tree"
)

// layoutText lays out a flow and returns the lines as "page x text" in points,
// rounded.
func layoutText(t *testing.T, body, region, flow string) ([]string, error) {
	t.Helper()
	root, err := tree.Parse(strings.NewReader(`<fo:root xmlns:fo="http://www.w3.org/1999/XSL/Format" font-size="10pt" line-height="10pt" widows="1" orphans="1">
<fo:layout-master-set><fo:simple-page-master master-name="p" page-width="210pt" page-height="100pt">
<fo:region-body ` + body + `/>` + region + `</fo:simple-page-master></fo:layout-master-set>
<fo:page-sequence master-reference="p"><fo:flow flow-name="xsl-region-body">` + flow + `</fo:flow></fo:page-sequence></fo:root>`))
	if err != nil {
		return nil, err
	}
	doc, err := Layout(root, Options{})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range doc.Pages {
		var walk func(as []areatree.Area)
		walk = func(as []areatree.Area) {
			for _, a := range as {
				switch v := a.(type) {
				case *areatree.Container:
					walk(v.Children)
				case *areatree.GlyphRun:
					var b strings.Builder
					for _, g := range v.Glyphs {
						b.WriteString(g.Text)
					}
					// The top edge of the line in steps of 10 pt.
					out = append(out, fmt.Sprintf("%d %d %d %s", p.Number, v.Origin.X/areatree.Pt, v.Origin.Y/areatree.Pt/10, b.String()))
				}
			}
		}
		walk(p.Areas)
	}
	return out, nil
}

func lines(from, to int, attrs string) string {
	var b strings.Builder
	for i := from; i <= to; i++ {
		fmt.Fprintf(&b, "<fo:block %s>%d</fo:block>", attrs, i)
	}
	return b.String()
}

func note(cite, body string) string {
	return "<fo:footnote><fo:inline>" + cite + "</fo:inline><fo:footnote-body>" + body + "</fo:footnote-body></fo:footnote>"
}

const two = `column-count="2" column-gap="10pt"`

func TestColumns(t *testing.T) {
	for _, tc := range []struct{ name, body, flow, want string }{
		{"fill one after the other", two, lines(1, 12, ""), "1 0 9 10|1 110 0 11|1 110 1 12"},
		{"column break", two, lines(1, 2, "") + `<fo:block break-before="column">x</fo:block><fo:block break-before="page">y</fo:block>`,
			"1 110 0 x|2 0 0 y"},
		{"column break in the last column", two, lines(1, 11, "") + `<fo:block break-before="column">x</fo:block>`, "2 0 0 x"},
		{"balanced before a span", two, lines(1, 5, "") + `<fo:block span="all">s</fo:block>` + lines(6, 6, ""),
			"1 0 2 3|1 110 0 4|1 110 1 5|1 0 3 s|1 0 4 6"},
		{"balanced before an empty span", two, lines(1, 4, "") + `<fo:block span="all"/>`, "1 0 1 2|1 110 0 3|1 110 1 4"},
		{"three columns are even", `column-count="3" column-gap="0pt"`, lines(1, 7, "") + `<fo:block span="all">s</fo:block>`,
			"1 0 2 3|1 70 0 4|1 70 1 5|1 140 0 6|1 140 1 7|1 0 3 s"},
		{"a heading stays with the columns after it", two,
			`<fo:block span="all">` + lines(1, 9, "") + `</fo:block><fo:block span="all" keep-with-next="always">h</fo:block>` + lines(11, 11, ""),
			"1 0 8 9|2 0 0 h|2 0 1 11"},
		{"balanced before a heading that moves to the next page", two,
			lines(1, 18, "") + `<fo:block span="all" keep-with-next="always">h</fo:block>` + lines(20, 20, ""),
			"1 0 8 9|1 110 0 10|1 110 1 11|1 110 2 12|1 110 3 13|1 110 4 14|1 110 5 15|1 110 6 16|1 110 7 17|1 110 8 18|2 0 0 h|2 0 1 20"},
		{"a keep that leaves no room for the footer overflows as little as possible", "",
			`<fo:table table-layout="fixed" width="80pt"><fo:table-column/><fo:table-footer><fo:table-row><fo:table-cell>` + lines(30, 31, "") +
				`</fo:table-cell></fo:table-row></fo:table-footer><fo:table-body><fo:table-row keep-together="always" keep-with-next="always"><fo:table-cell>` + lines(1, 8, "") +
				`</fo:table-cell></fo:table-row><fo:table-row><fo:table-cell>` + lines(9, 14, "") + `</fo:table-cell></fo:table-row></fo:table-body></fo:table>`,
			"1 0 8 9|1 0 9 30|1 0 10 31|2 0 0 10"},
		{"keep within the page moves to the next page", two,
			lines(1, 12, "") + `<fo:block keep-together.within-page="always">` + lines(13, 24, "") + `</fo:block>`,
			"1 110 1 12|2 0 0 13|2 0 1 14"},
		{"keep within the column", two, lines(1, 8, "") + `<fo:block keep-together.within-column="always">` + lines(9, 11, "") + `</fo:block>`,
			"1 0 7 8|1 110 0 9"},
		{"a footnote in the second column shortens the first", two, lines(1, 11, "") + "<fo:block>a" + note("*", "<fo:block>n</fo:block>") + "</fo:block>",
			"1 0 8 9|1 110 0 10|1 110 1 11|1 110 2 a|1 115 2 *|1 0 9 n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := layoutText(t, tc.body, "", tc.flow)
			if err != nil {
				t.Fatal(err)
			}
			if s := strings.Join(got, "|"); !strings.Contains(s, tc.want) {
				t.Errorf("lines:\n%s\nexpected:\n%s", s, tc.want)
			}
		})
	}
}

func TestFootnotes(t *testing.T) {
	for _, tc := range []struct{ name, flow, want string }{
		{"at the bottom of the page", "<fo:block>a" + note("1", "<fo:block>n1</fo:block>") + note("2", "<fo:block>n2</fo:block>") + "</fo:block>",
			"1 0 8 n1|1 0 9 n2"},
		{"the citation moves with its footnote", lines(1, 9, "") + "<fo:block>a" + note("1", "<fo:block>n</fo:block>") + "</fo:block>",
			"1 0 8 9|2 0 0 a|2 5 0 1|2 0 9 n"},
		{"a long footnote is continued", lines(1, 7, "") + "<fo:block>a" + note("1", lines(11, 18, "")) + "</fo:block><fo:block>b</fo:block>",
			"1 0 8 11|1 0 9 12|2 0 0 b|2 0 4 13"},
		{"cited in a repeated table footer", `<fo:table table-layout="fixed" width="100%"><fo:table-column/><fo:table-footer><fo:table-row><fo:table-cell><fo:block>f` +
			note("1", "<fo:block>n</fo:block>") + `</fo:block></fo:table-cell></fo:table-row></fo:table-footer><fo:table-body><fo:table-row><fo:table-cell>` +
			lines(1, 12, "") + `</fo:table-cell></fo:table-row></fo:table-body></fo:table>`,
			"1 0 7 8|1 0 8 f|1 2 8 1|1 0 9 n|2 0 0 9|2 0 1 10|2 0 2 11|2 0 3 12|2 0 4 f|2 2 4 1"},
		{"a footnote longer than two pages", "<fo:block>a" + note("1", lines(11, 40, "")) + "</fo:block><fo:block>b</fo:block>",
			"1 0 9 19|2 0 0 20"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := layoutText(t, "", "", tc.flow)
			if err != nil {
				t.Fatal(err)
			}
			if s := strings.Join(got, "|"); !strings.Contains(s, tc.want) {
				t.Errorf("lines:\n%s\nexpected:\n%s", s, tc.want)
			}
		})
	}
}

func TestColumnErrors(t *testing.T) {
	for _, tc := range []struct{ body, flow, code string }{
		{`column-count="0"`, "<fo:block/>", "PDX-FO-393"},
		{`column-count="3" column-gap="200pt"`, "<fo:block/>", "PDX-FO-394"},
		{"", "<fo:block>" + note("1", "<fo:block>"+note("2", "<fo:block/>")+"</fo:block>") + "</fo:block>", "PDX-FO-391"},
		{"", "<fo:block><fo:footnote><fo:inline>1</fo:inline></fo:footnote></fo:block>", "PDX-FO-392"},
		{"", "<fo:wrapper>text</fo:wrapper>", "PDX-FO-107"},
		{"", "<fo:block><fo:wrapper><fo:table-row/></fo:wrapper></fo:block>", "PDX-FO-112"},
	} {
		if _, err := layoutText(t, tc.body, "", tc.flow); err == nil || !strings.Contains(err.Error(), tc.code) {
			t.Errorf("%s %s: got %v, expected %s", tc.body, tc.flow, err, tc.code)
		}
	}
}

func TestWrapper(t *testing.T) {
	got, err := layoutText(t, "", "", `<fo:block>a <fo:wrapper start-indent="20pt">b<fo:block>c</fo:block>d</fo:wrapper> e</fo:block>`)
	if err != nil {
		t.Fatal(err)
	}
	// The text around the block stays in one line.
	if s := strings.Join(got, "|"); !strings.Contains(s, "1 0 0 a |") || !strings.Contains(s, "1 20 1 c|1 0 2 d|") {
		t.Error(s)
	}
}

// Without keeps every table fits its pages, no line may overlap another one or
// leave the page, and header and footer stay in one piece.
func TestRandomTables(t *testing.T) {
	for seed := int64(0); seed < 150; seed++ {
		r := rand.New(rand.NewSource(seed))
		row := func(tag string, most int) string {
			var b strings.Builder
			b.WriteString("<fo:table-row>")
			for c := 0; c < 2; c++ {
				b.WriteString("<fo:table-cell>")
				for i, n := 0, 1+r.Intn(most); i < n; i++ {
					x := ""
					if tag == "b" && r.Intn(12) == 0 {
						x = note("*", "<fo:block>n</fo:block>")
					}
					fmt.Fprintf(&b, "<fo:block>%s%d%s</fo:block>", tag, i, x)
				}
				b.WriteString("</fo:table-cell>")
			}
			return b.String() + "</fo:table-row>"
		}
		body := ""
		if r.Intn(3) == 0 {
			body = two
		}
		flow := lines(1, r.Intn(9), "") + `<fo:table table-layout="fixed" width="80pt"><fo:table-column column-width="40pt"/><fo:table-column column-width="40pt"/>` +
			"<fo:table-header>" + row("h", 2) + "</fo:table-header><fo:table-footer>" + row("f", 2) + "</fo:table-footer><fo:table-body>"
		for i, n := 0, 2+r.Intn(5); i < n; i++ {
			flow += row("b", 5)
		}
		flow += "</fo:table-body></fo:table>" + lines(1, r.Intn(3), "")
		got, err := layoutText(t, body, "", flow)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[[3]int]string{}
		for _, l := range got {
			var page, x, y int
			var s string
			fmt.Sscanf(l, "%d %d %d %s", &page, &x, &y, &s)
			at := [3]int{page, x, y}
			if o, ok := seen[at]; ok || y > 9 {
				t.Fatalf("seed %d: %q over %q or below the page at %v\n%s\n%s", seed, s, o, at, flow, strings.Join(got, "\n"))
			}
			seen[at] = s
			if (s == "h1" || s == "f1") && !strings.HasSuffix(seen[[3]int{page, x, y - 1}], "0") {
				t.Fatalf("seed %d: the row with %q is broken at %v\n%s\n%s", seed, s, at, flow, strings.Join(got, "\n"))
			}
		}
	}
}
