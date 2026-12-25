package model

import (
	"regexp"
	"slices"
	"strings"

	"github.com/tim-riep/pdx/msg"
)

// Patterns from the XSD of the template format (Length, Lengths, Color), each
// also with a reference to a token such as $primaer.
const tokenRef = `\$[A-Za-z_][A-Za-z0-9_.\-]*`

var (
	lengthRe  = regexp.MustCompile(`^(-?[0-9]+(\.[0-9]+)?(pt|mm|cm|in|pc|px|%)|0|` + tokenRef + `)$`)
	columnRe  = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?(pt|mm|cm|in|pc|px|%|\*)$`)
	oneLength = `(-?[0-9]+(\.[0-9]+)?(pt|mm|cm|in|pc|px|%)?|` + tokenRef + `)`
	lengthsRe = regexp.MustCompile(`^` + oneLength + `( ` + oneLength + `){0,3}$`)
	colorRe   = regexp.MustCompile(`^(#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?|[a-z]+|` + tokenRef + `)$`)
	tokenRe   = regexp.MustCompile(`^` + tokenRef + `$`)
	numberRe  = regexp.MustCompile(`^[0-9]+$`)
)

// checkValue checks a value against the kind of the property and returns an
// understandable message. The XSD check afterwards remains the binding one.
func checkValue(p Property, v string) error {
	if v == "" {
		if p.Required {
			return msg.Errorf("PDX-DES-218", "%s is required", p.Name)
		}
		return nil
	}
	ok := true
	hint := ""
	switch p.Kind {
	case "length":
		ok = lengthRe.MatchString(v) || p.Name == "width" && columnRe.MatchString(v)
		hint = "a length like 20mm or 12pt or a token like $spacing"
	case "lengths":
		ok = lengthsRe.MatchString(v)
		hint = "one to four lengths like 5mm or 5mm 10mm"
	case "color":
		ok = colorRe.MatchString(v)
		hint = "a color like #336699 or a token like $primary"
	case "font":
		ok = tokenRe.MatchString(v)
		hint = "a font token like $body"
	case "enum":
		ok = slices.Contains(p.Enum, v)
		hint = "one of the values " + strings.Join(p.Enum, ", ")
	case "bool":
		ok = v == "true" || v == "false"
		hint = "true or false"
	case "number":
		ok = numberRe.MatchString(v)
		hint = "an integer"
	case "id", "ref":
		ok = idRe.MatchString(v)
		hint = "a name of letters, digits, hyphen, dot or underscore, starting with a letter"
	}
	if !ok {
		return msg.Errorf("PDX-DES-219", "%s: \"%s\" is invalid, expected is %s", p.Name, v, hint)
	}
	return nil
}

var idRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.\-]*$`)
