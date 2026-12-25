// Package pkg loads, validates and writes template packages: ZIP files or
// directories with template.xml and the folders schema (data XSD), assets
// (fonts, images, ICC), samples (sample data) and texts.
//
// Writing is deterministic: entries sorted, fixed timestamp, fixed
// compression and template.xml in canonical form. Equal packages yield
// byte-identical ZIP files, changes stay readable in Git.
package pkg

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tim-riep/pdx/internal/flate"
	"github.com/tim-riep/pdx/internal/xmlsafe"
	"github.com/tim-riep/pdx/msg"
	"github.com/tim-riep/pdx/template"
)

// Limits against degenerate packages (ZIP bombs).
const (
	MaxFiles     = 10_000
	MaxFileSize  = 64 << 20
	MaxTotalSize = 512 << 20
)

// Folders that a package may contain.
var dirs = []string{"schema", "assets", "samples", "texts"}

// zipTime is the fixed timestamp of all entries.
var zipTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// Package is a loaded template package.
type Package struct {
	Template *template.Template
	// Files contains all other files under their path with forward slashes.
	Files map[string][]byte
}

// Open loads a package from a ZIP file or a directory.
func Open(p string) (*Package, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return ReadDir(p)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return Read(data)
}

// Read loads a package from ZIP data.
func Read(data []byte) (*Package, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, msg.Errorf("PDX-TPL-201", "the template package is not a ZIP file: %w", err)
	}
	if len(zr.File) > MaxFiles {
		return nil, msg.Errorf("PDX-TPL-202", "the template package has more than %d files", MaxFiles)
	}
	files := map[string][]byte{}
	var total int64
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		if f.UncompressedSize64 > MaxFileSize {
			return nil, msg.Errorf("PDX-TPL-203", "%s is larger than %d MiB", f.Name, MaxFileSize>>20)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, msg.Errorf("", "%s: %w", f.Name, err)
		}
		b, err := io.ReadAll(io.LimitReader(rc, MaxFileSize+1))
		rc.Close()
		if err != nil {
			return nil, msg.Errorf("", "%s: %w", f.Name, err)
		}
		if len(b) > MaxFileSize {
			return nil, msg.Errorf("PDX-TPL-203", "%s is larger than %d MiB", f.Name, MaxFileSize>>20)
		}
		total += int64(len(b))
		if total > MaxTotalSize {
			return nil, msg.Errorf("PDX-TPL-204", "the unpacked template package is larger than %d MiB", MaxTotalSize>>20)
		}
		if _, dup := files[f.Name]; dup {
			return nil, msg.Errorf("PDX-TPL-205", "%s is a duplicate in the package", f.Name)
		}
		files[f.Name] = b
	}
	return build(files)
}

// ReadDir loads a package from a directory, for example during development.
func ReadDir(dir string) (*Package, error) {
	files := map[string][]byte{}
	var total int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// Hidden folders such as .git do not belong to the package.
			if p != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if strings.HasPrefix(path.Base(name), ".") {
			return nil // .DS_Store and similar
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() > MaxFileSize {
			return msg.Errorf("PDX-TPL-203", "%s is larger than %d MiB", name, MaxFileSize>>20)
		}
		total += info.Size()
		if total > MaxTotalSize || len(files) >= MaxFiles {
			return msg.Errorf("PDX-TPL-206", "the directory is too large for a template package")
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[name] = b
		return nil
	})
	if err != nil {
		return nil, err
	}
	return build(files)
}

// checkXML refuses XML files with entity declarations (template, schemas,
// samples). They go to the parser of go-xslt, see internal/xmlsafe.
func checkXML(name string, b []byte) error {
	switch path.Ext(name) {
	case ".xml", ".xsd", ".xsl", ".xslt":
		if err := xmlsafe.Check(b); err != nil {
			return msg.Errorf("", "%s: %w", name, err)
		}
	}
	return nil
}

// checkPath checks a path in the package.
func checkPath(name string) error {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") || path.Clean(name) != name ||
		name == ".." || strings.HasPrefix(name, "../") {
		return msg.Errorf("PDX-TPL-207", "path %q in the package is not allowed", name)
	}
	if name == "template.xml" {
		return nil
	}
	top := strings.SplitN(name, "/", 2)[0]
	for _, d := range dirs {
		if top == d && strings.Contains(name, "/") {
			return nil
		}
	}
	return msg.Errorf("PDX-TPL-208", "file %q does not belong in a template package, allowed are template.xml and the folders %s", name, strings.Join(dirs, ", "))
}

func build(files map[string][]byte) (*Package, error) {
	for name, b := range files {
		if err := checkPath(name); err != nil {
			return nil, err
		}
		if err := checkXML(name, b); err != nil {
			return nil, err
		}
	}
	src, ok := files["template.xml"]
	if !ok {
		return nil, msg.Errorf("PDX-TPL-209", "template.xml is missing in the package")
	}
	tpl, err := template.Parse(src)
	if err != nil {
		return nil, err
	}
	delete(files, "template.xml")
	p := &Package{Template: tpl, Files: files}
	if err := p.checkRefs(); err != nil {
		return nil, err
	}
	return p, nil
}

// checkRefs checks that files referenced by the template are in the package.
func (p *Package) checkRefs() error {
	var errs template.Errors
	need := func(n *template.Node, attr, file string) {
		if _, ok := p.Files[file]; !ok {
			errs = append(errs, &template.Error{ID: n.NearestID(), Line: n.Line, Col: n.Col,
				Code: "PDX-TPL-210", Msg: fmt.Sprintf("%s refers to %q, the file is missing in the package", attr, file)})
		}
	}
	root := p.Template.Root
	if s, ok := root.Attr("schema"); ok {
		need(root, "schema", s)
	}
	var walk func(n *template.Node)
	walk = func(n *template.Node) {
		if n.Kind != template.Element {
			return
		}
		switch n.Name {
		case "image":
			need(n, "src", n.Get("src", ""))
		case "attachment":
			if s := n.Get("source", ""); s != "data" {
				need(n, "source", s)
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// File returns a file from the package.
func (p *Package) File(name string) ([]byte, bool) {
	b, ok := p.Files[name]
	return b, ok
}

// Names returns the paths of all files except template.xml, sorted.
func (p *Package) Names() []string {
	names := make([]string, 0, len(p.Files))
	for n := range p.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Samples returns the paths of the sample data.
func (p *Package) Samples() []string {
	var out []string
	for _, n := range p.Names() {
		if strings.HasPrefix(n, "samples/") {
			out = append(out, n)
		}
	}
	return out
}

// Schemas returns the main XSD (from template/@schema) and all XSD files
// under schema/ for xs:import and xs:include.
func (p *Package) Schemas() (main string, all map[string][]byte) {
	all = map[string][]byte{}
	for n, b := range p.Files {
		if strings.HasPrefix(n, "schema/") && strings.HasSuffix(n, ".xsd") {
			all[n] = b
		}
	}
	main, _ = p.Template.Root.Attr("schema")
	return main, all
}

// Write writes the package deterministically as a ZIP.
func (p *Package) Write(w io.Writer) error {
	zw := zip.NewWriter(w)
	zw.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestCompression)
	})
	put := func(name string, data []byte) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: zipTime}
		h.SetMode(0o644)
		f, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}
	if err := put("template.xml", template.Write(p.Template)); err != nil {
		return err
	}
	for _, n := range p.Names() {
		if err := put(n, p.Files[n]); err != nil {
			return err
		}
	}
	return zw.Close()
}

// New builds a package from a loaded template and files without reading the
// template again. Paths and references are checked as when loading.
func New(t *template.Template, files map[string][]byte) (*Package, error) {
	if files == nil {
		files = map[string][]byte{}
	}
	for name := range files {
		if name == "template.xml" {
			return nil, msg.Errorf("PDX-TPL-211", "template.xml does not belong in the other files")
		}
		if err := checkPath(name); err != nil {
			return nil, err
		}
		if err := checkXML(name, files[name]); err != nil {
			return nil, err
		}
	}
	p := &Package{Template: t, Files: files}
	if err := p.checkRefs(); err != nil {
		return nil, err
	}
	return p, nil
}

// WriteDir writes the package to a directory: template.xml canonically and
// all files. Each file is first written completely and then renamed. Files
// in the package folders that the package no longer contains are deleted.
// Other files in the directory (such as .git) are kept.
func (p *Package) WriteDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	put := func(name string, data []byte) error {
		dst := filepath.Join(dir, filepath.FromSlash(name))
		if old, err := os.ReadFile(dst); err == nil && bytes.Equal(old, data) {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		tmp, err := os.CreateTemp(filepath.Dir(dst), ".pdx-*")
		if err != nil {
			return err
		}
		if _, err := tmp.Write(data); err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
			return err
		}
		if err := tmp.Close(); err != nil {
			os.Remove(tmp.Name())
			return err
		}
		if err := os.Chmod(tmp.Name(), 0o644); err != nil {
			os.Remove(tmp.Name())
			return err
		}
		return os.Rename(tmp.Name(), dst)
	}
	if err := put("template.xml", template.Write(p.Template)); err != nil {
		return err
	}
	for _, n := range p.Names() {
		if err := put(n, p.Files[n]); err != nil {
			return err
		}
	}
	for _, d := range dirs {
		root := filepath.Join(dir, d)
		err := filepath.WalkDir(root, func(fp string, e fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				return nil
			}
			rel, err := filepath.Rel(dir, fp)
			if err != nil {
				return err
			}
			if _, ok := p.Files[filepath.ToSlash(rel)]; !ok {
				return os.Remove(fp)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Bytes returns the package as ZIP data.
func (p *Package) Bytes() ([]byte, error) {
	var b bytes.Buffer
	if err := p.Write(&b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
