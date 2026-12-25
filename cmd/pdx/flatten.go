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

// cmdFlatten converts a filled-in form into a static PDF in the chosen
// profile. The inputs are read and checked as in extract-data, invalid data
// is not flattened.
func cmdFlatten(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("flatten", flag.ContinueOnError)
	fs.SetOutput(stderr)
	tplPath := fs.String("template", "", "template (ZIP or directory) the form was created with")
	out := fs.String("o", "", "output file (default: input with the suffix -flat.pdf)")
	prof := fs.String("profile", "", "conformance profiles, comma separated (default: profile of the template)")
	base := fs.String("data", "", "base data into which the values are inserted (default: data embedded in the PDF)")
	lang := fs.String("lang", "", "language of the template, as for rendering")
	date := fs.String("creation-date", "", "creation date RFC 3339 (default: SOURCE_DATE_EPOCH or now)")
	pos, err := parse(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 || *tplPath == "" {
		fmt.Fprintf(stderr, "pdx flatten: %v\n", msg.New("PDX-CLI-201", "expected exactly one PDF file and --template"))
		return 2
	}
	created, err := creationDate(*date)
	if err != nil {
		fmt.Fprintf(stderr, "pdx flatten: %v\n", err)
		return 2
	}
	in, err := os.ReadFile(pos[0])
	if err != nil {
		fmt.Fprintf(stderr, "pdx flatten: %v\n", err)
		return 2
	}
	var baseData []byte
	if *base != "" {
		if baseData, err = os.ReadFile(*base); err != nil {
			fmt.Fprintf(stderr, "pdx flatten: %v\n", err)
			return 2
		}
	}
	p, err := pkg.Open(*tplPath)
	if err != nil {
		printErr(stderr, "flatten", err)
		return 2
	}
	tpl, err := pdx.CompileTemplate(p, *lang)
	if err != nil {
		printErr(stderr, "flatten", err)
		return 2
	}
	res, err := tpl.Flatten(in, baseData, pdx.TemplateOptions{Options: pdx.Options{Profile: *prof, CreationDate: created}})
	if err != nil {
		printErr(stderr, "flatten", err)
		return 1
	}
	if *out == "" {
		*out = strings.TrimSuffix(pos[0], filepath.Ext(pos[0])) + "-flat.pdf"
	}
	if err := os.WriteFile(*out, res.PDF, 0o644); err != nil {
		fmt.Fprintf(stderr, "pdx flatten: %v\n", err)
		return 2
	}
	fmt.Fprintf(stdout, "%s: %d pages, flattened\n", *out, len(res.Tree.Pages))
	return 0
}
