package pdx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/pdx/msg"
	"github.com/tim-riep/pdx/template/pkg"
)

const foHead = `<fo:root xmlns:fo="http://www.w3.org/1999/XSL/Format" xmlns:x="urn:x"><fo:layout-master-set>` +
	`<fo:simple-page-master master-name="p" page-width="10cm" page-height="10cm"><fo:region-body/></fo:simple-page-master>` +
	`</fo:layout-master-set><fo:page-sequence master-reference="p"><fo:flow flow-name="xsl-region-body">` + "\n"

const foTail = `</fo:flow></fo:page-sequence></fo:root>`

func warnOpts() Options {
	return Options{Profile: "pdf-1.7", CreationDate: time.Unix(0, 0).UTC()}
}

func TestWarnings(t *testing.T) {
	in := foHead + `<fo:block text-shadow="1pt 1pt red" x:hint="1">a</fo:block>
<fo:block text-shadow="1pt 1pt red" font-stretch="normal" padding-top.length="1pt">b</fo:block>
<fo:block font-siez="8pt" space-before.optimal="1pt">c<x:note>d</x:note></fo:block>` + foTail
	res, err := Render(strings.NewReader(in), warnOpts())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, w := range res.Warnings {
		got = append(got, w.Error())
	}
	want := []string{
		`2:1: PDX-FO-402: text-shadow="1pt 1pt red" is not supported on fo:block and has no effect (2 times)`,
		`2:1: PDX-FO-404: the attribute hint of the namespace urn:x has no effect`,
		`4:1: PDX-FO-401: fo:block: XSL-FO has no property font-siez`,
		`4:1: PDX-FO-401: fo:block: XSL-FO has no property space-before.optimal`,
		`4:55: PDX-FO-403: the element note of the namespace urn:x has no effect here`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	opts := warnOpts()
	opts.FailOnWarnings = true
	file := filepath.Join(t.TempDir(), "in.fo")
	if err := os.WriteFile(file, []byte(in), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = RenderFile(file, opts)
	if err == nil || strings.Count(err.Error(), file+":") != 5 || msg.Code(err) != "PDX-FO-402" {
		t.Errorf("strict: %v (%s)", err, msg.Code(err))
	}
}

// Properties that only work on some elements, and hyphenation without patterns.
func TestWarningsByElement(t *testing.T) {
	in := foHead + `<fo:block width="3cm" height="auto" left="1pt">a<fo:leader leader-pattern="use-content">.</fo:leader></fo:block>
<fo:block-container width="3cm" height="3cm" absolute-position="absolute" top="1cm"><fo:block span="all">b</fo:block></fo:block-container>
<fo:table table-layout="fixed" width="100%"><fo:table-column background-color="red" column-width="3cm"/><fo:table-body><fo:table-row height="1cm"><fo:table-cell><fo:block/></fo:table-cell></fo:table-row></fo:table-body></fo:table>
<fo:block span="all" hyphenate="true">c</fo:block>
<fo:block hyphenate="true" xml:lang="tr">d</fo:block>
<fo:block hyphenate="true" xml:lang="de">e</fo:block>` + foTail
	res, err := Render(strings.NewReader(in), warnOpts())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, w := range res.Warnings {
		got = append(got, w.Error())
	}
	want := []string{
		`2:1: PDX-FO-402: left="1pt" is not supported on fo:block and has no effect`,
		`2:1: PDX-FO-402: width="3cm" is not supported on fo:block and has no effect`,
		`2:49: PDX-FO-402: leader-pattern="use-content" is not supported on fo:leader and has no effect`,
		`3:85: PDX-FO-402: span="all" is not supported on fo:block and has no effect`,
		`4:45: PDX-FO-402: background-color="red" is not supported on fo:table-column and has no effect`,
		`5:1: PDX-FO-407: hyphenate="true" has no effect without a language`,
		`6:1: PDX-FO-406: hyphenate="true" has no effect, there is no hyphenation for the language "tr"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The FO generated from templates must not contain anything without effect.
func TestTemplatesWithoutWarnings(t *testing.T) {
	for _, name := range []string{"musterrechnung", "formular"} {
		p, err := pkg.Open(filepath.Join("testdata/templates", name))
		if err != nil {
			t.Fatal(err)
		}
		samples := p.Samples()
		data, _ := p.File(samples[0])
		opts := TemplateOptions{Options: Options{CreationDate: time.Unix(0, 0).UTC(), FailOnWarnings: true}}
		if _, err := RenderTemplate(p, data, opts); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
