// Command pdx creates PDF files from XSL-FO or templates and validates them
// with veraPDF.
//
//	pdx render eingabe.fo -o ausgabe.pdf --profile pdfa-3b \
//	    --attach daten.xml:Data:text/xml \
//	    --creation-date 2026-01-01T00:00:00Z
//	pdx render --template vorlage.zip daten.xml -o ausgabe.pdf --strict
//	pdx compile vorlage.zip -o vorlage.xsl
//	pdx check vorlage.zip
//	pdx verify ausgabe.pdf --profile pdfa-3b
//
// Exit codes: 0 success, 1 validation failed or rendering error,
// 2 usage error.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/pdx"
	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/font"
	"github.com/tim-riep/pdx/msg"
	"github.com/tim-riep/pdx/pdf/profile"
	"github.com/tim-riep/pdx/verapdf"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

const usage = `pdx %s: XSL-FO and templates to PDF up to PDF/A and PDF/UA

Usage:
  pdx render <input.fo> [-o output.pdf] [--profile NAME] [--attach FILE:RELATIONSHIP:MIME[:DESCRIPTION]]...
             [--creation-date RFC3339] [--font FILE]... [--area-tree FILE] [--strict]
  pdx render --template <template> <data.xml> [-o output.pdf] [--strict] [--lang LANGUAGE]
             [--fo FILE] and the other options of render
  pdx compile <template> [-o template.xsl] [--lang LANGUAGE] [--source-map FILE]
  pdx check <template> [--format text|json]
  pdx fmt [-w] <template.xml>
  pdx pack <directory> [-o template.zip]
  pdx verify <file.pdf> [--profile NAME] [--format text|json]
  pdx structure <file.pdf>
  pdx extract-data <form.pdf> --template <template> [-o data.xml] [--data base.xml]
  pdx flatten <form.pdf> --template <template> [-o flat.pdf] [--profile NAME] [--data base.xml]
  pdx sign <input.pdf> --signer pkcs12:file.p12|remote:URL [-o signed.pdf] [--level B-B|B-T|B-LT|B-LTA]
             [--tsa URL] [--field NAME] [--reason TEXT] [--location TEXT] [--contact TEXT]
             Password from PDX_SIGN_PASSWORD or prompt, token from PDX_SIGN_TOKEN, never as an argument
  pdx licenses [--list]   License of pdx and of all included third-party components
  pdx version

A template is a ZIP package or a directory with template.xml.
Messages carry a code such as PDX-FO-101, see docs/messages.md.

Profiles: %s
`

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintf(stderr, usage, pdx.Version, strings.Join(profile.Names(), ", "))
		return 2
	}
	switch args[0] {
	case "render":
		return cmdRender(args[1:], stdout, stderr)
	case "verify":
		return cmdVerify(args[1:], stdout, stderr)
	case "compile":
		return cmdCompile(args[1:], stdout, stderr)
	case "check":
		return cmdCheck(args[1:], stdout, stderr)
	case "fmt":
		return cmdFmt(args[1:], stdout, stderr)
	case "pack":
		return cmdPack(args[1:], stdout, stderr)
	case "structure":
		return cmdStructure(args[1:], stdout, stderr)
	case "extract-data":
		return cmdExtract(args[1:], stdout, stderr)
	case "flatten":
		return cmdFlatten(args[1:], stdout, stderr)
	case "sign":
		return cmdSign(args[1:], stdout, stderr)
	case "licenses":
		return cmdLicenses(args[1:], stdout, stderr)
	case "version":
		fmt.Fprintf(stdout, "pdx %s (veraPDF %s)\n", pdx.Version, verapdf.Version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprintf(stdout, usage, pdx.Version, strings.Join(profile.Names(), ", "))
		return 0
	}
	fmt.Fprintf(stderr, "pdx: %v\n", msg.Errorf("PDX-CLI-205", "unknown command %q", args[0]))
	return 2
}

// multi collects repeatable flags.
type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

// parse allows flags before and after the positional argument.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func cmdRender(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("o", "", "output file (default: input with the extension .pdf)")
	prof := fs.String("profile", "", "conformance profiles, comma separated (default: profile of the template, otherwise "+pdx.DefaultProfile+")")
	date := fs.String("creation-date", "", "creation date RFC 3339 (default: SOURCE_DATE_EPOCH or now)")
	tree := fs.String("area-tree", "", "also write the area tree as text to this file")
	tpl := fs.String("template", "", "template (ZIP or directory), the input is then data")
	strict := fs.Bool("strict", false, "with --template: validate the data against the data XSD before typesetting, otherwise: treat warnings as errors")
	lang := fs.String("lang", "", "language of the texts and formats of a template")
	foOut := fs.String("fo", "", "also write the generated FO of a template to this file")
	tagged := fs.Bool("tagged", false, "write tagged PDF with a structure tree even if the profile does not require it")
	var attach, fonts multi
	fs.Var(&attach, "attach", "attachment FILE:RELATIONSHIP:MIME[:DESCRIPTION], repeatable")
	fs.Var(&fonts, "font", "additional font file, repeatable")
	pos, err := parse(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "pdx render: %v\n", msg.New("PDX-CLI-202", "expected exactly one input file"))
		return 2
	}
	in := pos[0]
	if *out == "" {
		*out = strings.TrimSuffix(in, filepath.Ext(in)) + ".pdf"
	}
	created, err := creationDate(*date)
	if err != nil {
		fmt.Fprintf(stderr, "pdx render: %v\n", err)
		return 2
	}
	opts := pdx.Options{Profile: *prof, CreationDate: created, Tagged: *tagged}
	for _, a := range attach {
		att, err := parseAttach(a)
		if err != nil {
			fmt.Fprintf(stderr, "pdx render: %v\n", err)
			return 2
		}
		opts.Attachments = append(opts.Attachments, att)
	}
	if len(fonts) > 0 {
		opts.Fonts = font.NewRegistry()
		for _, f := range fonts {
			if _, err := opts.Fonts.AddFile(f); err != nil {
				fmt.Fprintf(stderr, "pdx render: %v\n", err)
				return 1
			}
		}
	}
	if *tpl != "" {
		return renderTemplate(*tpl, in, *out, pdx.TemplateOptions{Options: opts, Lang: *lang, Strict: *strict}, *foOut, *tree, stdout, stderr)
	}
	if *lang != "" || *foOut != "" {
		fmt.Fprintf(stderr, "pdx render: %v\n", msg.New("PDX-CLI-203", "--lang and --fo only apply with --template"))
		return 2
	}
	opts.FailOnWarnings = *strict
	res, err := pdx.RenderFile(in, opts)
	if err != nil {
		fmt.Fprintf(stderr, "pdx render: %v\n", err)
		return 1
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(stderr, "warning: %s:%v\n", in, w)
	}
	if err := os.WriteFile(*out, res.PDF, 0o644); err != nil {
		fmt.Fprintf(stderr, "pdx render: %v\n", err)
		return 1
	}
	if *tree != "" {
		if err := os.WriteFile(*tree, areatree.Dump(res.Tree), 0o644); err != nil {
			fmt.Fprintf(stderr, "pdx render: %v\n", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "%s: %d pages, %d bytes, profile %s\n", *out, len(res.Tree.Pages), len(res.PDF), res.Profile)
	return 0
}

// creationDate reads the date from the flag, otherwise from
// SOURCE_DATE_EPOCH, otherwise the current time applies (then the output is
// not reproducible).
func creationDate(v string) (time.Time, error) {
	if v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return time.Time{}, msg.Errorf("PDX-CLI-101", "--creation-date %q is not an RFC 3339 date", v)
		}
		return t, nil
	}
	if s := os.Getenv("SOURCE_DATE_EPOCH"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return time.Time{}, msg.Errorf("PDX-CLI-102", "SOURCE_DATE_EPOCH %q is not a number", s)
		}
		return time.Unix(n, 0).UTC(), nil
	}
	return time.Now().UTC().Truncate(time.Second), nil
}

// parseAttach reads FILE:RELATIONSHIP:MIME[:DESCRIPTION]. The path may
// contain colons, the split happens at the last ones. The MIME type
// always contains a slash, a last part without a slash is the description
// (PDF/UA-2 requires it, ISO 14289-2 8.14.1). It must not contain a
// colon.
func parseAttach(v string) (areatree.Attachment, error) {
	desc := ""
	if k := strings.LastIndex(v, ":"); k > 0 && !strings.Contains(v[k+1:], "/") {
		desc, v = v[k+1:], v[:k]
	}
	i := strings.LastIndex(v, ":")
	j := -1
	if i > 0 {
		j = strings.LastIndex(v[:i], ":")
	}
	if j <= 0 {
		return areatree.Attachment{}, msg.Errorf("PDX-CLI-103", "--attach %q: expected FILE:RELATIONSHIP:MIME or FILE:RELATIONSHIP:MIME:DESCRIPTION", v)
	}
	file, rel, mime := v[:j], v[j+1:i], v[i+1:]
	data, err := os.ReadFile(file)
	if err != nil {
		return areatree.Attachment{}, msg.Errorf("PDX-CLI-104", "--attach: %w", err)
	}
	return areatree.Attachment{
		Name: filepath.Base(file), MIMEType: mime, Relationship: areatree.Relationship(rel), Data: data, Description: desc,
	}, nil
}

func cmdVerify(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	prof := fs.String("profile", pdx.DefaultProfile, "conformance profile")
	format := fs.String("format", "text", "output format text or json")
	pos, err := parse(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "pdx verify: %v\n", msg.New("PDX-CLI-204", "expected exactly one PDF file"))
		return 2
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "pdx verify: %v\n", msg.Errorf("PDX-CLI-206", "unknown format %q", *format))
		return 2
	}
	flavours, err := verapdf.Flavours(*prof)
	if err != nil {
		fmt.Fprintf(stderr, "pdx verify: %v\n", err)
		return 2
	}
	ctx := context.Background()
	runner, err := verapdf.Detect(ctx, func(s string) { fmt.Fprintln(stderr, "pdx verify:", s) })
	if err != nil {
		fmt.Fprintf(stderr, "pdx verify: %v\n", err)
		return 1
	}
	// One run per claimed standard, the result holds only if all of them
	// pass.
	var reports []*verapdf.Report
	failed := false
	for _, flavour := range flavours {
		rep, err := runner.Validate(ctx, pos[0], flavour)
		if err != nil {
			var pe *os.PathError
			if errors.As(err, &pe) {
				fmt.Fprintf(stderr, "pdx verify: %v\n", err)
				return 2
			}
			fmt.Fprintf(stderr, "pdx verify: %v\n", err)
			return 1
		}
		rep.File = pos[0]
		reports = append(reports, rep)
		failed = failed || rep.Failed()
	}
	if *format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if len(reports) == 1 {
			enc.Encode(reports[0])
		} else {
			enc.Encode(reports)
		}
	} else {
		fmt.Fprintf(stdout, "%s\n", pos[0])
		for _, rep := range reports {
			rep.WriteText(stdout)
		}
	}
	if failed {
		return 1
	}
	return 0
}
