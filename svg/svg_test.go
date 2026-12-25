package svg

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func parse(t *testing.T, body string) *Drawing {
	t.Helper()
	d, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 100 100">` + body + `</svg>`))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSize(t *testing.T) {
	for in, want := range map[string][2]float64{
		`width="2in" height="25.4mm"`:                   {192, 96},
		`viewBox="0 0 30 60"`:                           {30, 60},
		`viewBox="0 0 30 60" width="15"`:                {15, 30},
		`viewBox="0 0 30 60" height="100%"`:             {30, 60},
		`viewBox="0,0,30,60" width="10pt" height="1in"`: {10 * 96. / 72, 96},
	} {
		d, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg" ` + in + `/>`))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if math.Abs(d.Width-want[0])+math.Abs(d.Height-want[1]) > 1e-9 {
			t.Errorf("%s: %gx%g, want %v", in, d.Width, d.Height, want)
		}
	}
}

func TestErrors(t *testing.T) {
	deep := strings.Repeat("<g>", 100) + strings.Repeat("</g>", 100)
	bomb := `<g id="a0"><path d="M0 0h1"/></g>`
	for i := 1; i < 12; i++ {
		u := `<use href="#a` + string(rune('0'+(i-1)%10)) + strings.Repeat("x", (i-1)/10) + `"/>`
		bomb += `<g id="a` + string(rune('0'+i%10)) + strings.Repeat("x", i/10) + `">` + strings.Repeat(u, 10) + `</g>`
	}
	const open = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1">`
	for name, c := range map[string][2]string{
		"no size":      {`<svg xmlns="http://www.w3.org/2000/svg"/>`, "PDX-SVG-104"},
		"not closed":   {open + `<g>`, "PDX-SVG-101"},
		"other root":   {`<html/>`, "PDX-SVG-103"},
		"nesting":      {open + deep + `</svg>`, "PDX-SVG-102"},
		"loop":         {open + `<g id="a"><use href="#a"/></g></svg>`, "PDX-SVG-106"},
		"empty uses":   {open + strings.ReplaceAll(bomb, `<path d="M0 0h1"/>`, "") + `</svg>`, "PDX-SVG-107"},
		"mutual loop":  {open + `<g id="a"><use href="#b"/></g><g id="b"><use href="#a"/></g></svg>`, "PDX-SVG-10"},
		"billion uses": {open + bomb + `</svg>`, "PDX-SVG-107"},
		"entity":       {`<!DOCTYPE svg [<!ENTITY a "x"><!ENTITY b "&a;&a;">]>` + open + `<g id="&b;"/></svg>`, "PDX-SVG-101"},
	} {
		_, err := Parse([]byte(c[0]))
		if err == nil || !strings.Contains(err.Error(), c[1]) {
			t.Errorf("%s: %v, want %s", name, err, c[1])
		}
	}
}

func TestUnsupported(t *testing.T) {
	d := parse(t, `<text>a</text><text>b</text><image/><rect width="9" height="9" filter="url(#f)" fill="url(#none) red"/>
	  <style>g rect { fill: red } @media print { .x { fill: red } }</style><use href="other.svg#x"/><foo xmlns="urn:x"/><path d="M0 0 L5 5 x"/>`)
	want := []string{"style selector g rect", "style rule @media", "element text", "element image", "filter",
		`fill with a reference "#none" without target`, `reference "other.svg#x" to another file`, "invalid path data"}
	if got := strings.Join(d.Unsupported, "|"); got != strings.Join(want, "|") {
		t.Errorf("got\n%s\nwant\n%s", got, strings.Join(want, "|"))
	}
}

func TestSwitch(t *testing.T) {
	d := parse(t, `<switch><rect width="1" height="1" systemLanguage="de"/><rect width="2" height="2" requiredExtensions="urn:x"/><rect width="3" height="3"/><rect width="4" height="4"/></switch>`)
	if len(d.Items) != 1 {
		t.Fatalf("%d items, want the one without conditions", len(d.Items))
	}
	if p := d.Items[0].(*Shape).Path; !strings.Contains(fmt.Sprint(p), "3") {
		t.Errorf("wrong alternative: %v", p)
	}
}

func TestStyleOrder(t *testing.T) {
	d := parse(t, `<style>rect{fill:#010101} .a{fill:#020202} #i{fill:#030303} .b{fill:#040404 !important}</style>
	  <rect width="1" height="1" fill="red"/><rect class="a" width="1" height="1"/><rect class="a" id="i" width="1" height="1"/>
	  <rect class="a" width="1" height="1" style="fill:#050505"/><rect class="a b" width="1" height="1" style="fill:#050505"/>`)
	for i, want := range []float64{1, 2, 3, 5, 4} {
		if c := d.Items[i].(*Shape).Fill.(Color); math.Abs(c[0]*255-want) > 1e-9 {
			t.Errorf("rect %d: fill %g, want %g", i, c[0]*255, want)
		}
	}
}

func TestPath(t *testing.T) {
	for in, want := range map[string]string{
		"M1 2 3 4z":            "MLZ",
		"m1-2.5l.5.5,1,1zl2 2": "MLLZML",
		"M0 0A5 5 0 1110 0":    "MCC",
		"M0 0A0 5 0 0 1 10 0":  "ML",
		"M0 0Q1 1 2 0T4 0t1 1": "MCCC",
		"M0 0 L 1":             "M",
		"L 1 1":                "",
		"M0 0 1e1 1E-1h1v1":    "MLLL",
	} {
		p, _ := parsePath(in)
		if string(p.Ops) != want {
			t.Errorf("%s: %s, want %s", in, p.Ops, want)
		}
	}
	p, _ := parsePath("M0 0A5 5 0 0 1 10 0")
	x0, y0, x1, y1, _ := p.bounds()
	if math.Abs(x0)+math.Abs(y0+5)+math.Abs(x1-10)+math.Abs(y1) > 0.01 {
		t.Errorf("half circle: %g %g %g %g", x0, y0, x1, y1)
	}
}

func TestIs(t *testing.T) {
	for in, want := range map[string]bool{"<svg/>": true, "\xef\xbb\xbf <?xml version='1.0'?><!-- a --><svg>": true, "<html><svg/></html>": false, "GIF": false, "": false} {
		if Is([]byte(in)) != want {
			t.Errorf("Is(%q) = %v", in, !want)
		}
	}
}

func FuzzParse(f *testing.F) {
	data, err := os.ReadFile(filepath.Join("..", "testdata", "images", "shapes.svg"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	f.Add([]byte(`<svg viewBox="0 0 1 1"><path d="M0 0a1 1 0 0 0 1 1z" stroke="red" stroke-dasharray="1%"/></svg>`))
	f.Fuzz(func(t *testing.T, b []byte) {
		d, err := Parse(b)
		if err != nil {
			return
		}
		var walk func(items []Item)
		walk = func(items []Item) {
			for _, it := range items {
				if g, ok := it.(*Group); ok {
					walk(g.Items)
				}
			}
		}
		walk(d.Items)
	})
}
