// Command messages collects the messages of pdx from the source code and
// writes docs/messages.md: per code the text, its place and what to do.
// Explanations come from internal/tools/messages/help.txt.
package main

import (
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

//go:embed help.txt
var helpText string

var codeRE = regexp.MustCompile(`^PDX-[A-Z]+-[0-9]{3}$`)

// verbs are replaced by an ellipsis in the documentation.
var verbs = regexp.MustCompile(`%[-+#0-9.]*[a-zA-Z]`)

// Message is a message code with its texts and packages.
type Message struct {
	Code  string
	Texts []string
	Pkgs  []string
}

// areas name the groups of codes in the order of the documentation.
var areas = []struct{ prefix, title string }{
	{"PDX-CLI", "Command line"},
	{"PDX-GEN", "General"},
	{"PDX-FO", "XSL-FO: reading, properties and layout"},
	{"PDX-FONT", "Fonts and hyphenation"},
	{"PDX-IMG", "Images"},
	{"PDX-SVG", "SVG"},
	{"PDX-BAR", "Barcodes"},
	{"PDX-TPL", "Templates: package, schema, compiler and bindings"},
	{"PDX-DATA", "Data and form data"},
	{"PDX-PDF", "Writing and reading PDF"},
	{"PDX-CONF", "Conformance: PDF/A and PDF/UA"},
	{"PDX-SIGN", "Signatures and time stamps"},
	{"PDX-VERA", "Validation with veraPDF"},
	{"PDX-SRV", "Server"},
	{"PDX-DES", "Designer"},
}

// documented reports whether an area contains a code.
func documented(code string) bool {
	for _, a := range areas {
		if strings.HasPrefix(code, a.prefix+"-") {
			return true
		}
	}
	return false
}

func main() {
	root := flag.String("root", ".", "root of the repository")
	check := flag.Bool("check", false, "only compare, exit code 1 on a difference")
	flag.Parse()
	msgs, problems, err := Collect(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "messages:", err)
		os.Exit(1)
	}
	out := filepath.Join(*root, "docs", "messages.md")
	for _, m := range msgs {
		if !documented(m.Code) {
			problems = append(problems, m.Code+": no area of the documentation has this prefix")
		}
	}
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, "messages:", p)
	}
	doc := Markdown(msgs, Help())
	if *check {
		if old, err := os.ReadFile(out); err != nil || !bytes.Equal(old, doc) {
			fmt.Fprintln(os.Stderr, "messages: docs/messages.md is out of date, run make messages")
			os.Exit(1)
		}
	} else if err := os.WriteFile(out, doc, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "messages:", err)
		os.Exit(1)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
}

// Help reads the explanations, one per line as "CODE text".
func Help() map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(helpText, "\n") {
		if code, text, ok := strings.Cut(l, " "); ok && codeRE.MatchString(code) {
			m[code] = text
		}
	}
	return m
}

// skipped are directories without messages for users.
func skipped(rel string) bool {
	switch rel {
	case ".git", "out", "prototype", "testdata", "deploy", "dssval", "msg", "internal/flate", "internal/fopcompare", "internal/fosuite",
		"internal/testpki", "internal/testutil", "internal/tools", "designer/frontend", "designer/packaging", "designer/build":
		return true
	}
	return false
}

// Collect reads all messages. problems are codes with different texts and
// errors without a code.
func Collect(root string) (msgs []*Message, problems []string, err error) {
	byCode := map[string]*Message{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipped(rel) || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		pkg := filepath.ToSlash(filepath.Dir(rel))
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if s, ok := n.Fun.(*ast.SelectorExpr); ok {
					if x, ok := s.X.(*ast.Ident); ok && (x.Name == "fmt" && s.Sel.Name == "Errorf" || x.Name == "errors" && s.Sel.Name == "New") {
						problems = append(problems, fmt.Sprintf("%s:%d: error without a code, use the package msg", rel, fset.Position(n.Pos()).Line))
					}
				}
				for i, a := range n.Args {
					if c := code(a); c != "" {
						text := ""
						if i+1 < len(n.Args) {
							text = literal(n.Args[i+1])
						}
						add(byCode, c, text, pkg)
					}
				}
			case *ast.CompositeLit:
				var c, text string
				for _, e := range n.Elts {
					kv, ok := e.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					switch k, _ := kv.Key.(*ast.Ident); {
					case k == nil:
					case k.Name == "Code":
						c = code(kv.Value)
					case k.Name == "Msg" || k.Name == "Message" || k.Name == "Title":
						text = literal(kv.Value)
					}
				}
				if c != "" {
					add(byCode, c, text, pkg)
				}
			case *ast.ReturnStmt:
				for _, r := range n.Results {
					if l, ok := r.(*ast.BasicLit); ok && code(l) != "" {
						add(byCode, code(l), "", pkg)
					}
				}
			}
			return true
		})
		return nil
	})
	for _, m := range byCode {
		if len(m.Texts) > 1 {
			problems = append(problems, fmt.Sprintf("%s has different texts: %q", m.Code, m.Texts))
		}
		sort.Strings(m.Pkgs)
		msgs = append(msgs, m)
	}
	slices.SortFunc(msgs, func(a, b *Message) int { return strings.Compare(a.Code, b.Code) })
	sort.Strings(problems)
	return msgs, problems, err
}

func add(m map[string]*Message, code, text, pkg string) {
	e := m[code]
	if e == nil {
		e = &Message{Code: code}
		m[code] = e
	}
	if text != "" && !slices.Contains(e.Texts, text) {
		e.Texts = append(e.Texts, text)
	}
	if !slices.Contains(e.Pkgs, pkg) {
		e.Pkgs = append(e.Pkgs, pkg)
	}
}

// code returns the message code in an expression, also from
// cmp.Or(msg.Code(err), "PDX-...").
func code(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(e.Value); err == nil && codeRE.MatchString(s) {
			return s
		}
	case *ast.CallExpr:
		if s, ok := e.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Or" {
			for _, a := range e.Args {
				if c := code(a); c != "" {
					return c
				}
			}
		}
	}
	return ""
}

// literal returns the string literals in an expression, other parts as %v.
func literal(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			s, _ := strconv.Unquote(e.Value)
			return s
		}
	case *ast.BinaryExpr:
		return literal(e.X) + literal(e.Y)
	case *ast.CallExpr:
		if s, ok := e.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Sprintf" && len(e.Args) > 0 {
			return literal(e.Args[0])
		}
	}
	return "%v"
}

// Markdown writes the documentation.
func Markdown(msgs []*Message, help map[string]string) []byte {
	var b bytes.Buffer
	b.WriteString(`# Message codes

Generated with ` + "`make messages`" + ` from the source code, do not edit by hand.

Every message of pdx has a code. It stays the same across versions, the text
may change. A new message gets a new code, a removed code is not reused.

- The command line prints ` + "`12:5: PDX-FO-111: text`" + `, with line and column where known and
  the ID of the template element in square brackets.
- ` + "`pdx check --format json`" + ` has the code in the field ` + "`Code`" + `.
- The server has it in the field ` + "`code`" + ` of the problem and of every finding.
- Go programs read it with ` + "`msg.Code(err)`" + `.

If a message wraps another one, the code of the inner message applies, because
it names the cause. An ellipsis (…) stands for a value.
`)
	for _, a := range areas {
		var rows []*Message
		for _, m := range msgs {
			if strings.HasPrefix(m.Code, a.prefix+"-") {
				rows = append(rows, m)
			}
		}
		if len(rows) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s (%s)\n\n| Code | Message | Explanation |\n| --- | --- | --- |\n", a.title, a.prefix)
		for _, m := range rows {
			text := "see explanation"
			if len(m.Texts) > 0 {
				text = m.Texts[0]
			}
			text = strings.ReplaceAll(verbs.ReplaceAllString(strings.ReplaceAll(text, `%q`, `"…"`), "…"), "%%", "%")
			fmt.Fprintf(&b, "| %s | %s | %s |\n", m.Code, cell(text), cell(help[m.Code]))
		}
	}
	return b.Bytes()
}

func cell(s string) string {
	s = strings.NewReplacer("|", `\|`, "\n", " ", "<", "&lt;", "*", `\*`).Replace(strings.TrimSpace(s))
	return s
}
