package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"

	"github.com/tim-riep/pdx/sign"
	"github.com/tim-riep/pdx/verapdf"
)

// verifyReport is the result of veraPDF per flavour.
type verifyReport struct {
	Profile   string          `json:"profile"`
	Compliant bool            `json:"conformant"`
	Findings  []verifyFinding `json:"findings,omitempty"`
	Exception string          `json:"exception,omitempty"`
}

type verifyFinding struct {
	Specification string `json:"specification"`
	Clause        string `json:"clause"`
	Test          string `json:"test"`
	Description   string `json:"description"`
	FailedChecks  int    `json:"failedChecks"`
}

// verify checks a PDF with veraPDF: POST /v1/verify?profile=pdfa-3b. The
// PDF is kept in a temporary file only for the duration of the check,
// which is deleted afterwards.
func (s *Server) verify(w http.ResponseWriter, r *http.Request) {
	if s.Verifier == nil {
		writeProblem(w, Problem{Status: http.StatusNotImplemented, Code: "PDX-SRV-218", Title: "veraPDF is not configured"})
		return
	}
	prof := r.URL.Query().Get("profile")
	if prof == "" {
		prof = "pdfa-3b"
	}
	flavours, err := verapdf.Flavours(prof)
	if err != nil {
		writeProblem(w, Problem{Status: http.StatusBadRequest, Code: "PDX-SRV-219", Title: "Invalid profile", Detail: err.Error()})
		return
	}
	data, ok := readBody(w, r, s.cfg.MaxPDF)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.Timeout.Duration*4)
	defer cancel()
	if !s.acquire(ctx) {
		writeProblem(w, Problem{Status: http.StatusServiceUnavailable, Code: "PDX-SRV-204", Title: "Busy"})
		return
	}
	defer s.release()
	dir, err := os.MkdirTemp("", "pdx-verify-")
	if err != nil {
		writeProblem(w, Problem{Status: http.StatusInternalServerError, Code: "PDX-SRV-220", Title: "No temporary file possible"})
		return
	}
	defer os.RemoveAll(dir)
	file := dir + "/dokument.pdf"
	if err := os.WriteFile(file, data, 0o600); err != nil {
		writeProblem(w, Problem{Status: http.StatusInternalServerError, Code: "PDX-SRV-220", Title: "No temporary file possible"})
		return
	}
	all := true
	var reports []verifyReport
	for _, fl := range flavours {
		rep, err := s.Verifier.Validate(ctx, file, fl)
		if err != nil {
			writeProblem(w, Problem{Status: http.StatusBadGateway, Code: "PDX-SRV-221", Title: "veraPDF failed"})
			return
		}
		vr := verifyReport{Profile: rep.Profile, Compliant: !rep.Failed(), Exception: rep.Exception}
		for _, f := range rep.Findings {
			vr.Findings = append(vr.Findings, verifyFinding{f.Specification, f.Clause, f.TestNumber, f.Description, f.FailedChecks})
		}
		all = all && vr.Compliant
		reports = append(reports, vr)
	}
	writeJSON(w, http.StatusOK, map[string]any{"conformant": all, "reports": reports})
}

// sign signs a PDF with the signer of the service according to PAdES:
// POST /v1/sign?level=B-T&field=&reason=&location=. The key stays in the
// service or at the signing service, it never leaves memory.
func (s *Server) sign(w http.ResponseWriter, r *http.Request) {
	if s.Signer == nil {
		writeProblem(w, Problem{Status: http.StatusNotImplemented, Code: "PDX-SRV-222", Title: "Signing is not configured"})
		return
	}
	q := r.URL.Query()
	data, ok := readBody(w, r, s.cfg.MaxPDF)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.Timeout.Duration*2)
	defer cancel()
	if !s.acquire(ctx) {
		writeProblem(w, Problem{Status: http.StatusServiceUnavailable, Code: "PDX-SRV-204", Title: "Busy"})
		return
	}
	defer s.release()
	opt := sign.PDFOptions{Level: sign.Level(q.Get("level")), Field: q.Get("field"), Reason: q.Get("reason"), Location: q.Get("location"), TSA: s.TSA}
	out, err := sign.SignPDF(ctx, data, s.Signer, opt)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			writeProblem(w, Problem{Status: http.StatusGatewayTimeout, Code: "PDX-SRV-213", Title: "Time limit exceeded"})
			return
		}
		writeProblem(w, Problem{Type: typeBase + "sign", Status: http.StatusUnprocessableEntity, Code: "PDX-SRV-223", Title: "Signing failed", Findings: splitErrors(err)})
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Length", strconv.Itoa(len(out)))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(out)
}

// splitErrors splits an error joined with errors.Join into findings.
func splitErrors(err error) []Finding {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		var out []Finding
		for _, e := range j.Unwrap() {
			out = append(out, splitErrors(e)...)
		}
		return out
	}
	return []Finding{finding(err)}
}
