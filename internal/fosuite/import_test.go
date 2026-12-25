package fosuite

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tim-riep/pdx/internal/fopcompare"
)

const disabledHeader = `Disabled cases of the FO test suites with a reason, one line per case. The
tools rewrite lines with reasons of the import and the reference (see
internal/fosuite), all others stay.`

// TestImportFOP imports the test cases from a FOP source tree:
// PDX_SUITE_IMPORT_FOP=<path>/fop-2.11/fop/test/layoutengine.
func TestImportFOP(t *testing.T) {
	src := os.Getenv("PDX_SUITE_IMPORT_FOP")
	if src == "" {
		t.Skip("set PDX_SUITE_IMPORT_FOP to test/layoutengine of a FOP source tree")
	}
	root, err := fopcompare.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(DataDir(root), "disabled.txt")
	disabled, err := ReadList(path)
	if err != nil {
		t.Fatal(err)
	}
	n, err := ImportFOP(src, root, disabled)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteList(path, disabledHeader, disabled); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d cases imported, %d disabled", n, len(disabled))
}

// TestImportW3C downloads the W3C XSL Test Suite and stores the cases as FO
// (PDX_W3C=1, needs network access on the first run).
func TestImportW3C(t *testing.T) {
	if os.Getenv("PDX_W3C") != "1" {
		t.Skip("set PDX_W3C=1 to download the W3C suite")
	}
	root, err := fopcompare.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(DataDir(root), "disabled.txt")
	disabled, err := ReadList(path)
	if err != nil {
		t.Fatal(err)
	}
	n, err := PrepareW3C(root, disabled)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteList(path, disabledHeader, disabled); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d W3C cases ready", n)
}
