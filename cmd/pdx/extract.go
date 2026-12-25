package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tim-riep/pdx"
	"github.com/tim-riep/pdx/msg"
	"github.com/tim-riep/pdx/template/pkg"
)

// cmdExtract reads the values of a filled-in form back into the data and
// checks them against the data XSD of the template. If the data is invalid,
// it writes it anyway, reports all errors and exits with 1.
func cmdExtract(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("extract-data", flag.ContinueOnError)
	fs.SetOutput(stderr)
	tplPath := fs.String("template", "", "template (ZIP or directory) the form was created with")
	out := fs.String("o", "", "output file (default: input with the extension .xml)")
	base := fs.String("data", "", "base data into which the values are inserted (default: data embedded in the PDF)")
	lang := fs.String("lang", "", "language of the template, as for rendering")
	pos, err := parse(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || *tplPath == "" {
		fmt.Fprintf(stderr, "pdx extract-data: %v\n", msg.New("PDX-CLI-201", "expected exactly one PDF file and --template"))
		return 2
	}
	pdf, err := os.ReadFile(pos[0])
	if err != nil {
		fmt.Fprintf(stderr, "pdx extract-data: %v\n", err)
		return 2
	}
	var baseData []byte
	if *base != "" {
		if baseData, err = os.ReadFile(*base); err != nil {
			fmt.Fprintf(stderr, "pdx extract-data: %v\n", err)
			return 2
		}
	}
	p, err := pkg.Open(*tplPath)
	if err != nil {
		printErr(stderr, "extract-data", err)
		return 2
	}
	tpl, err := pdx.CompileTemplate(p, *lang)
	if err != nil {
		printErr(stderr, "extract-data", err)
		return 2
	}
	if *out == "" {
		*out = strings.TrimSuffix(pos[0], filepath.Ext(pos[0])) + ".xml"
	}
	data, err := tpl.ExtractData(pdf, baseData)
	if e, ok := pdx.IsExtractError(err); ok {
		if werr := os.WriteFile(*out, e.Data, 0o644); werr != nil {
			fmt.Fprintf(stderr, "pdx extract-data: %v\n", werr)
			return 2
		}
		fmt.Fprintf(stderr, "pdx extract-data: %s written, but invalid:\n%v\n", *out, err)
		return 1
	}
	if err != nil {
		printErr(stderr, "extract-data", err)
		return 1
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintf(stderr, "pdx extract-data: %v\n", err)
		return 2
	}
	fmt.Fprintf(stdout, "%s: data valid against the data XSD\n", *out)
	return 0
}
