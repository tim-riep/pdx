package render

import (
	"fmt"
	"strings"

	"github.com/tim-riep/pdx/msg"
	"github.com/tim-riep/pdx/pdf/profile"
)

// CheckError is a finding of the pre-check for Tagged PDF with the
// template ID of the element, empty for the whole document.
type CheckError struct {
	ID   string
	Code string
	Msg  string
}

func (e *CheckError) Error() string {
	if e.ID == "" {
		return msg.Join(e.Code, e.Msg)
	}
	return "[" + e.ID + "] " + msg.Join(e.Code, e.Msg)
}

// CheckErrors are all findings of the pre-check in document order.
type CheckErrors []*CheckError

func (es CheckErrors) Error() string {
	parts := make([]string, len(es))
	for i, e := range es {
		parts[i] = e.Error()
	}
	return strings.Join(parts, "\n")
}

// check checks before writing what PDF/A level A and PDF/UA require and
// what must not be filled in automatically. Both require language and
// alternative texts, PDF/UA additionally title, header cells and tagged
// links, PDF/UA-1 also headings without gaps and links with
// text. All findings come at once.
func (t *tagger) check(c profile.Claim) error {
	var errs CheckErrors
	seen := map[string]bool{}
	page := -1
	add := func(id, code, format string, args ...any) {
		e := &CheckError{ID: id, Code: code, Msg: fmt.Sprintf(format, args...)}
		// Without a template ID, the page helps with finding it.
		if id == "" && page >= 0 {
			e.Msg += fmt.Sprintf(" (page %d)", page+1)
		}
		// An element across several pages reports only once.
		if id != "" {
			if seen[e.Error()] {
				return
			}
			seen[e.Error()] = true
		}
		errs = append(errs, e)
	}
	// clause names the references in the claimed standard: ua1 and ua2
	// for PDF/UA-1 and PDF/UA-2, pdfa for PDF/A level A. Empty means the
	// claimed standard does not require it.
	clause := func(ua1, ua2, pdfa string) string {
		var cs []string
		switch {
		case c.UA == 1 && ua1 != "":
			cs = append(cs, "ISO 14289-1 "+ua1)
		case c.UA == 2 && ua2 != "":
			cs = append(cs, "ISO 14289-2 "+ua2)
		}
		if c.PDFA > 0 && c.Level == "A" && pdfa != "" {
			cs = append(cs, fmt.Sprintf("ISO 19005-%d %s", c.PDFA, pdfa))
		}
		return strings.Join(cs, ", ")
	}
	m := t.doc.Meta
	if cl := clause("7.1", "8.11.1", ""); cl != "" && strings.TrimSpace(m.Title) == "" {
		add("", "PDX-CONF-201", "the document title is missing (template/@title or fo:declarations), %s requires dc:title", cl)
	}
	if cl := clause("7.2", "8.4.4", "6.7"); cl != "" && strings.TrimSpace(m.Lang) == "" {
		add("", "PDX-CONF-202", "the document language is missing (template/@lang or xml:lang on fo:root), %s", cl)
	}
	level := 0
	var walk func(se *structElem)
	walk = func(se *structElem) {
		page = -1
		if se.located {
			page = se.page
		}
		switch se.typ {
		case "Figure", "Formula":
			if cl := clause("7.3", "8.2.5.28.2", "6.7"); cl != "" && strings.TrimSpace(se.alt) == "" {
				add(se.id, "PDX-CONF-203", "%s without alternative text (alt or altBind), %s", typeLabel[se.typ], cl)
			}
		case "H1", "H2", "H3", "H4", "H5", "H6":
			// Only PDF/UA-1 requires headings without gaps.
			cl := clause("7.4.2", "", "")
			if cl == "" {
				break
			}
			n := int(se.typ[1] - '0')
			switch {
			case level == 0 && n != 1:
				add(se.id, "PDX-CONF-204", "the first heading is %s instead of H1, %s", se.typ, cl)
			case n > level+1 && level > 0:
				add(se.id, "PDX-CONF-205", "heading %s follows H%d, level H%d is missing, %s", se.typ, level, level+1, cl)
			}
			level = n
		case "Table":
			if cl := clause("7.5", "8.2.5.26", ""); cl != "" && !hasType(se, "TH") {
				add(se.id, "PDX-CONF-206", "table without header cells (header section or scope on cells), %s", cl)
			}
		case "Form":
			if cl := clause("7.18.1", "8.10.2.3", ""); cl != "" && se.form && strings.TrimSpace(se.label) == "" {
				add(se.id, "PDX-CONF-207", "form field without a label, %s requires an accessible name", cl)
			}
		case "Link":
			if cl := clause("7.18.5", "", ""); cl != "" && !hasText(se) {
				add(se.id, "PDX-CONF-208", "link without text, %s requires a description", cl)
			}
		}
		for _, k := range se.kids {
			if k.elem != nil {
				walk(k.elem)
			}
		}
	}
	walk(t.root)
	page = -1
	if cl := clause("7.18.4", "8.10.1", ""); cl != "" {
		for _, id := range t.artifactWidgets {
			add(id, "PDX-CONF-209", "form field in header, footer or artifact, %s requires a Form element in the structure tree", cl)
		}
	}
	if cl := clause("7.18.1", "8.2.5.20", ""); cl != "" {
		for _, l := range t.artifactLinks {
			add(l, "PDX-CONF-210", "link in header, footer or artifact, %s requires every annotation in the structure tree", cl)
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return errs
}

var typeLabel = map[string]string{"Figure": "figure", "Formula": "formula"}

func hasType(se *structElem, typ string) bool {
	for _, k := range se.kids {
		if k.elem != nil && (k.elem.typ == typ || hasType(k.elem, typ)) {
			return true
		}
	}
	return false
}

func hasText(se *structElem) bool {
	for _, k := range se.kids {
		if k.elem == nil && k.annot == nil {
			return true
		}
		if k.elem != nil && hasText(k.elem) {
			return true
		}
	}
	return false
}
