package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"

	"github.com/tim-riep/pdx/msg"
)

// batchResult is the entry of one record in results.json.
type batchResult struct {
	Data     string    `json:"data"`
	PDF      string    `json:"pdf,omitempty"`
	Pages    int       `json:"pages,omitempty"`
	Findings []Finding `json:"findings,omitempty"`
}

// batch renders all XML files of a ZIP with the same template:
// POST /v1/render/{id}/batch, parameters as for single rendering. The
// response is a streamed ZIP with one PDF per record in input order and
// results.json at the end. Since the status is fixed with the first byte,
// errors of individual records are in results.json, all at once.
func (s *Server) batch(w http.ResponseWriter, r *http.Request) {
	opts, bad := s.renderOptions(r)
	if len(bad) > 0 {
		writeProblem(w, Problem{Status: http.StatusBadRequest, Code: "PDX-SRV-201", Title: "Invalid parameters", Findings: bad})
		return
	}
	raw, ok := readBody(w, r, s.cfg.MaxBatch)
	if !ok {
		return
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		writeProblem(w, Problem{Status: http.StatusBadRequest, Code: "PDX-SRV-202", Title: "The body is not a ZIP"})
		return
	}
	var files []*zip.File
	var problems []Finding
	names := map[string]bool{}
	for _, f := range zr.File {
		base := path.Base(f.Name)
		if f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "__MACOSX/") || strings.HasPrefix(base, ".") || !strings.HasSuffix(strings.ToLower(base), ".xml") {
			continue
		}
		if names[base] {
			problems = append(problems, Finding{Code: "PDX-SRV-101", Message: fmt.Sprintf("file name %s occurs several times", base)})
		}
		names[base] = true
		if f.UncompressedSize64 > uint64(s.cfg.MaxBody) {
			problems = append(problems, Finding{Code: "PDX-SRV-102", Message: fmt.Sprintf("%s is larger than %d bytes", base, s.cfg.MaxBody)})
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		problems = append(problems, Finding{Code: "PDX-SRV-103", Message: "the ZIP contains no XML file"})
	}
	if len(files) > s.cfg.MaxBatchEntries {
		problems = append(problems, Finding{Code: "PDX-SRV-104", Message: fmt.Sprintf("%d records, at most %d are allowed", len(files), s.cfg.MaxBatchEntries)})
	}
	if len(problems) > 0 {
		writeProblem(w, Problem{Status: http.StatusUnprocessableEntity, Code: "PDX-SRV-203", Title: "Invalid batch", Findings: problems})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.BatchTimeout.Duration)
	defer cancel()
	if !s.acquire(ctx) {
		writeProblem(w, Problem{Status: http.StatusServiceUnavailable, Code: "PDX-SRV-204", Title: "Busy"})
		return
	}
	q := r.URL.Query()
	c, ver, err := s.template(ctx, r.PathValue("id"), q.Get("version"), q.Get("lang"))
	s.release()
	if err != nil {
		templateProblem(w, err)
		return
	}
	opts.Fonts = c.fonts
	opts.Context = ctx

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("X-Pdx-Template-Version", ver)
	w.Header().Set("Cache-Control", "no-store")
	zw := zip.NewWriter(w)
	type out struct {
		pdf []byte
		res batchResult
	}
	// Each round takes as many records as there are slots, written in order.
	// This keeps memory bounded.
	window := cap(s.sem)
	var results []batchResult
	for start := 0; start < len(files); start += window {
		end := min(start+window, len(files))
		outs := make([]out, end-start)
		var wg sync.WaitGroup
		for i := start; i < end; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				f := files[i]
				o := &outs[i-start]
				o.res.Data = path.Base(f.Name)
				data, err := readEntry(f, s.cfg.MaxBody)
				if err != nil {
					o.res.Findings = []Finding{finding(err)}
					return
				}
				if !s.acquire(ctx) {
					o.res.Findings = []Finding{{Code: "PDX-SRV-105", Message: "canceled: time limit or load"}}
					return
				}
				res, err := c.tpl.Render(data, opts)
				s.release()
				if err != nil {
					o.res.Findings = findings(err)
					return
				}
				o.pdf = res.PDF
				o.res.PDF = strings.TrimSuffix(o.res.Data, path.Ext(o.res.Data)) + ".pdf"
				o.res.Pages = len(res.Tree.Pages)
			}(i)
		}
		wg.Wait()
		for _, o := range outs {
			if o.pdf != nil {
				fw, err := zw.CreateHeader(&zip.FileHeader{Name: o.res.PDF, Method: zip.Deflate, Modified: opts.CreationDate})
				if err != nil {
					return
				}
				if _, err := fw.Write(o.pdf); err != nil {
					return
				}
				s.metrics.batch.Add(1)
			}
			results = append(results, o.res)
		}
		if f, ok := w.(http.Flusher); ok {
			zw.Flush()
			f.Flush()
		}
	}
	fw, err := zw.CreateHeader(&zip.FileHeader{Name: "results.json", Method: zip.Deflate, Modified: opts.CreationDate})
	if err == nil {
		enc := json.NewEncoder(fw)
		enc.SetIndent("", "  ")
		enc.Encode(map[string]any{"template": r.PathValue("id"), "version": ver, "documents": results})
	}
	zw.Close()
}

// readEntry reads an entry up to at most max bytes, even if the size in
// the header is wrong.
func readEntry(f *zip.File, max int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, msg.Errorf("PDX-SRV-106", "%s not readable: %v", f.Name, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, max+1))
	if err != nil {
		return nil, msg.Errorf("PDX-SRV-106", "%s not readable: %v", f.Name, err)
	}
	if int64(len(b)) > max {
		return nil, msg.Errorf("PDX-SRV-102", "%s is larger than %d bytes", f.Name, max)
	}
	return b, nil
}
