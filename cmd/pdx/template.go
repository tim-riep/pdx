package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tim-riep/pdx/check"
	"github.com/tim-riep/pdx/msg"

	"github.com/tim-riep/pdx"
	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/compile"
	"github.com/tim-riep/pdx/dataschema"
	"github.com/tim-riep/pdx/template"
	"github.com/tim-riep/pdx/template/pkg"
)

// printErr prints an error, template errors one per line with ID.
func printErr(w io.Writer, cmd string, err error) {
	var es template.Errors
	if errors.As(err, &es) {
		for _, e := range es {
			fmt.Fprintf(w, "pdx %s: %v\n", cmd, e)
		}
		return
	}
	fmt.Fprintf(w, "pdx %s: %v\n", cmd, err)
}

// stripExt removes .zip or a trailing slash.
func stripExt(p string) string {
	p = strings.TrimSuffix(p, string(filepath.Separator))
	return strings.TrimSuffix(p, ".zip")
}

func cmdCompile(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("compile", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("o", "", "output file (default: template with the extension .xsl)")
	lang := fs.String("lang", "", "language of the texts and formats (default: language of the template)")
	srcmap := fs.String("source-map", "", "also write the source map as JSON to this file")
	pos, err := parse(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "pdx compile: %v\n", msg.New("PDX-CLI-208", "expected exactly one template (ZIP or directory)"))
		return 2
	}
	p, err := pkg.Open(pos[0])
	if err != nil {
		printErr(stderr, "compile", err)
		return 1
	}
	facets := dataschema.PackageFacets(p)
	res, err := compile.Compile(p.Template, compile.Options{Lang: *lang, Enums: facets.Enums, MaxLengths: facets.MaxLengths})
	if err != nil {
		printErr(stderr, "compile", err)
		return 1
	}
	if *out == "" {
		*out = stripExt(pos[0]) + ".xsl"
	}
	if err := os.WriteFile(*out, res.XSLT, 0o644); err != nil {
		printErr(stderr, "compile", err)
		return 1
	}
	if *srcmap != "" {
		b, _ := json.MarshalIndent(res.SourceMap, "", "  ")
		if err := os.WriteFile(*srcmap, append(b, '\n'), 0o644); err != nil {
			printErr(stderr, "compile", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "%s: %d lines of XSLT\n", *out, strings.Count(string(res.XSLT), "\n"))
	return 0
}

// renderTemplate typesets data with a template (pdx render --template).
func renderTemplate(tplPath, data, out string, opts pdx.TemplateOptions, foOut, treeOut string, stdout, stderr io.Writer) int {
	p, err := pkg.Open(tplPath)
	if err != nil {
		printErr(stderr, "render", err)
		return 1
	}
	b, err := os.ReadFile(data)
	if err != nil {
		printErr(stderr, "render", err)
		return 2
	}
	tpl, err := pdx.CompileTemplate(p, opts.Lang)
	if err != nil {
		printErr(stderr, "render", err)
		return 1
	}
	if foOut != "" {
		fo, err := tpl.Compiled.Transform(b)
		if err != nil {
			printErr(stderr, "render", err)
			return 1
		}
		if err := os.WriteFile(foOut, fo, 0o644); err != nil {
			printErr(stderr, "render", err)
			return 1
		}
	}
	if opts.Profile == "" {
		opts.Profile = tpl.Profile()
	}
	res, err := tpl.Render(b, opts)
	if err != nil {
		printErr(stderr, "render", err)
		return 1
	}
	if out == "" {
		out = strings.TrimSuffix(data, filepath.Ext(data)) + ".pdf"
	}
	if err := os.WriteFile(out, res.PDF, 0o644); err != nil {
		printErr(stderr, "render", err)
		return 1
	}
	if treeOut != "" {
		if err := os.WriteFile(treeOut, areatree.Dump(res.Tree), 0o644); err != nil {
			printErr(stderr, "render", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "%s: %d pages, %d bytes, profile %s\n", out, len(res.Tree.Pages), len(res.PDF), opts.Profile)
	return 0
}

// cmdCheck validates a template: template schema, references in the
// package, compilation, bindings against the data XSD and the sample data.
func cmdCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format text or json")
	pos, err := parse(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "pdx check: %v\n", msg.New("PDX-CLI-208", "expected exactly one template (ZIP or directory)"))
		return 2
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "pdx check: %v\n", msg.Errorf("PDX-CLI-206", "unknown format %q", *format))
		return 2
	}
	findings := check.Path(pos[0])
	if *format == "json" {
		if findings == nil {
			findings = []dataschema.Finding{}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.Encode(findings)
	} else {
		for _, f := range findings {
			fmt.Fprintln(stdout, f)
		}
		if len(findings) == 0 {
			fmt.Fprintf(stdout, "%s: no findings\n", pos[0])
		}
	}
	if dataschema.HasErrors(findings) {
		return 1
	}
	return 0
}

// cmdFmt writes template.xml in canonical form.
func cmdFmt(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fmt", flag.ContinueOnError)
	fs.SetOutput(stderr)
	write := fs.Bool("w", false, "overwrite the file instead of writing to standard output")
	pos, err := parse(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "pdx fmt: %v\n", msg.New("PDX-CLI-209", "expected exactly one template.xml"))
		return 2
	}
	src, err := os.ReadFile(pos[0])
	if err != nil {
		printErr(stderr, "fmt", err)
		return 2
	}
	tpl, err := template.Parse(src)
	if err != nil {
		printErr(stderr, "fmt", err)
		return 1
	}
	out := template.Write(tpl)
	if !*write {
		stdout.Write(out)
		return 0
	}
	if string(out) == string(src) {
		return 0
	}
	if err := os.WriteFile(pos[0], out, 0o644); err != nil {
		printErr(stderr, "fmt", err)
		return 1
	}
	fmt.Fprintf(stdout, "%s: reformatted\n", pos[0])
	return 0
}

// cmdPack packs a template directory deterministically as a ZIP.
func cmdPack(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pack", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("o", "", "output file (default: directory with the extension .zip)")
	pos, err := parse(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "pdx pack: %v\n", msg.New("PDX-CLI-210", "expected exactly one template directory"))
		return 2
	}
	p, err := pkg.ReadDir(pos[0])
	if err != nil {
		printErr(stderr, "pack", err)
		return 1
	}
	b, err := p.Bytes()
	if err != nil {
		printErr(stderr, "pack", err)
		return 1
	}
	if *out == "" {
		*out = stripExt(pos[0]) + ".zip"
	}
	if err := os.WriteFile(*out, b, 0o644); err != nil {
		printErr(stderr, "pack", err)
		return 1
	}
	fmt.Fprintf(stdout, "%s: %d files, %d bytes\n", *out, len(p.Files)+1, len(b))
	return 0
}
