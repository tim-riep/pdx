package reader

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// readAll uses everything the package offers, errors are fine.
func readAll(data []byte) {
	f, err := Open(data)
	if err != nil {
		return
	}
	for i := 0; i < 20; i++ {
		o, _ := f.Get(Ref{i, 0})
		if s, ok := o.(*Stream); ok {
			f.Decode(s)
		}
	}
	f.Size()
	f.Pages()
	f.Fields()
	f.EmbeddedFiles()
	f.ReadStructure()
}

// damaged are files that made the reader panic, run out of memory or never
// return. The sections have no valid length, it is searched for.
func damaged() map[string][]byte {
	const head = "%PDF-1.7\n"
	end := func(at int) string { return fmt.Sprintf("\nstartxref\n%d\n%%%%EOF", at) }
	table := func(trailer string) string { return head + "xref\n0 0\ntrailer <<" + trailer + ">>" + end(len(head)) }
	object := func(body string) string {
		d := head + "1 0 obj " + body + " endobj\n"
		return d + fmt.Sprintf("xref\n1 1\n%010d 00000 n \ntrailer << /Root 1 0 R >>", len(head)) + end(len(d))
	}
	stream := func(dict, body string) string {
		return head + fmt.Sprintf("3 0 obj << /Type /XRef /Size 4 /Length %d %s >> stream\n%s\nendstream endobj", len(body), dict, body) + end(len(head))
	}
	predictor := func(columns string) string {
		z := string(deflate([]byte("\x02abcdefgh")))
		return object(fmt.Sprintf("<< /Length %d /Filter /FlateDecode /DecodeParms << /Predictor 12 /Columns %s >> >> stream\n%s\nendstream", len(z), columns, z))
	}
	out := map[string][]byte{}
	for name, s := range map[string]string{
		"negative XRefStm":            table("/XRefStm -5"),
		"negative Prev":               table("/Prev -5"),
		"XRefStm to itself":           table(fmt.Sprintf("/XRefStm %d", len(head))),
		"huge stream length":          object("<< /Length 9223372036854775800 >> stream\nabc\nendstream"),
		"negative predictor columns":  predictor("-5"),
		"predictor without memory":    predictor("4000000000000"),
		"predictor with 2 GB columns": predictor("2147483647"),
		"negative offset in objstm":   stream("/W [1 1 1] /Index [1 1 3 1] /N 1 /First -99", "\x02\x03\x00\x01\x09\x00"),
		"negative offset in xref":     stream("/W [1 8 0] /Index [1 1]", "\x01\xff\xff\xff\xff\xff\xff\xff\xf0"),
		"page tree with itself":       object("<< /Pages 1 0 R /Kids [1 0 R 1 0 R 1 0 R] >>"),
		"form fields with themselves": object("<< /AcroForm << /Fields [1 0 R] >> /T (a) /Kids [1 0 R 1 0 R 1 0 R] >>"),
		"names with themselves":       object("<< /Names << /EmbeddedFiles 1 0 R >> /Kids [1 0 R 1 0 R 1 0 R] >>"),
		"number tree with itself":     object("<< /StructTreeRoot << /ParentTree 1 0 R >> /Kids [1 0 R 1 0 R 1 0 R] >>"),
	} {
		out[name] = []byte(s)
	}
	return out
}

func TestDamagedFiles(t *testing.T) {
	for name, data := range damaged() {
		t.Run(name, func(t *testing.T) {
			done := make(chan any, 1)
			go func() {
				defer func() { done <- recover() }()
				readAll(data)
			}()
			select {
			case p := <-done:
				if p != nil {
					t.Errorf("panic: %v", p)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("no end")
			}
		})
	}
}

func FuzzOpen(f *testing.F) {
	for _, d := range damaged() {
		f.Add(d)
	}
	for _, n := range []string{"fliesstext.pdf", "formular.pdf"} {
		if d, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", n)); err == nil {
			f.Add(d)
		}
	}
	MaxDecoded = 1 << 20
	f.Fuzz(func(t *testing.T, data []byte) { readAll(data) })
}
