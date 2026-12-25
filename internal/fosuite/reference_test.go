package fosuite

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/tim-riep/pdx/internal/fopcompare"
)

const expectHeader = "Expectation from Apache FOP 2.11 (fop -r), generated with PDX_FOP=1 PDX_SUITE_UPDATE=1"

// TestReference generates the expectations of all active cases with FOP.
// PDX_SUITE=fop or w3c restricts it to one suite, PDX_SUITE_NEW=1 to cases
// without an expectation, for example after a repeated import.
func TestReference(t *testing.T) {
	if !fopcompare.Enabled() || os.Getenv("PDX_SUITE_UPDATE") != "1" {
		t.Skip("set PDX_FOP=1 and PDX_SUITE_UPDATE=1 to generate expectations with FOP")
	}
	ctx := context.Background()
	root, err := fopcompare.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	listPath := filepath.Join(DataDir(root), "disabled.txt")
	disabled, err := ReadList(listPath)
	if err != nil {
		t.Fatal(err)
	}
	cases, err := Cases(root)
	if err != nil {
		t.Fatal(err)
	}
	only := os.Getenv("PDX_SUITE")
	bySuite := map[string][]Case{}
	for _, c := range cases {
		if only != "" && c.Suite != only {
			continue
		}
		if os.Getenv("PDX_SUITE_NEW") == "1" {
			if _, err := os.Stat(filepath.Join(DataDir(root), c.Suite, "expect", filepath.Base(strings.TrimSuffix(c.File, ".fo"))+".txt")); err == nil {
				continue
			}
		}
		if why, ok := disabled[c.ID()]; ok {
			if !strings.HasPrefix(why, ReasonFOPFails) {
				continue
			}
			delete(disabled, c.ID()) // try again
		}
		bySuite[c.Suite] = append(bySuite[c.Suite], c)
	}
	for suite, cs := range bySuite {
		out := filepath.Join(root, "out", "suites", "ref", suite)
		// PDX_SUITE_REUSE=1 reuses the outputs of FOP and Poppler from the
		// last run, for example after a change to the evaluation.
		if os.Getenv("PDX_SUITE_REUSE") != "1" {
			os.RemoveAll(out)
			var files []string
			for _, c := range cs {
				files = append(files, c.File)
			}
			if err := fopcompare.RunFOPBatch(ctx, files, out, max(runtime.NumCPU()-2, 1)); err != nil {
				t.Fatal(err)
			}
			if err := fopcompare.PopplerBatch(ctx, out); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.MkdirAll(filepath.Join(DataDir(root), suite, "expect"), 0o755); err != nil {
			t.Fatal(err)
		}
		written := 0
		for _, c := range cs {
			e, why := expectFromFOP(out, c)
			if e == nil {
				disabled[c.ID()] = ReasonFOPFails + why
				os.Remove(ExpectFile(root, c))
				continue
			}
			if err := WriteExpect(ExpectFile(root, c), expectHeader, e); err != nil {
				t.Fatal(err)
			}
			written++
		}
		t.Logf("%s: %d expectations written", suite, written)
	}
	if err := WriteList(listPath, disabledHeader, disabled); err != nil {
		t.Fatal(err)
	}
}

// expectFromFOP builds the expectation from the area tree and pdftotext output.
func expectFromFOP(out string, c Case) (*Expect, string) {
	at, err := os.ReadFile(filepath.Join(out, c.Name+".at.xml"))
	if err != nil {
		return nil, lastLogLine(filepath.Join(out, c.Name+".log"))
	}
	_, lines, pages, err := fopcompare.ParseAreaTreeLines(at)
	if err != nil {
		return nil, "Area Tree unlesbar: " + oneLine(err.Error())
	}
	type key struct {
		page int
		text string
	}
	// Poppler supplies X, the area tree supplies text and baseline. Identical
	// texts on a page are matched by height, at equal height from left to
	// right. Poppler splits some lines, for example at a leader, so the order
	// alone is not sufficient.
	xs := map[key][]fopcompare.Line{}
	if bb, err := os.ReadFile(filepath.Join(out, c.Name+".bbox.html")); err == nil {
		if pl, _, err := fopcompare.ParseBBox(bb); err == nil {
			for _, l := range pl {
				k := key{l.Page, fopcompare.Norm(l.Text)}
				xs[k] = append(xs[k], l)
			}
		}
	}
	for k, q := range xs {
		sort.SliceStable(q, func(i, j int) bool {
			if math.Abs(q[i].Y-q[j].Y) > 0.5 {
				return q[i].Y < q[j].Y
			}
			return q[i].X < q[j].X
		})
		xs[k] = q
	}
	var ordered []fopcompare.ATLine
	for _, l := range lines {
		if fopcompare.Norm(l.Text) != "" {
			ordered = append(ordered, l)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Page != ordered[j].Page {
			return ordered[i].Page < ordered[j].Page
		}
		return ordered[i].Baseline < ordered[j].Baseline-0.5
	})
	e := &Expect{Pages: pages}
	for _, l := range ordered {
		text := fopcompare.Norm(l.Text)
		ln := Line{Page: l.Page, Y: l.Baseline, Text: textFor(c.Suite, l.Text)}
		k := key{l.Page, text}
		if q := xs[k]; len(q) > 0 {
			i := fopcompare.Nearest(q, l.Baseline)
			ln.X, ln.HasX = q[i].X, true
			xs[k] = append(q[:i:i], q[i+1:]...)
		}
		e.Lines = append(e.Lines, ln)
	}
	return e, ""
}

func lastLogLine(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "keine Ausgabe"
	}
	for _, l := range strings.Split(string(data), "\n") {
		if strings.Contains(l, "SEVERE") || strings.Contains(l, "Exception:") {
			return oneLine(l)
		}
	}
	return "kein Area Tree"
}
