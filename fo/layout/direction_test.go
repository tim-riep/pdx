package layout

import (
	"strings"
	"testing"
)

func TestRightToLeftIsAnError(t *testing.T) {
	for _, tc := range []struct{ flow, code string }{
		{"<fo:block>abc שלום</fo:block>", "PDX-FONT-117"},
		{"<fo:block>1 مرحبا</fo:block>", "PDX-FONT-117"},
		{`<fo:block-container writing-mode="rl-tb"><fo:block>a</fo:block></fo:block-container>`, "PDX-FO-113"},
		{`<fo:block direction="rtl">a</fo:block>`, "PDX-FO-113"},
		{`<fo:block><fo:instream-foreign-object><pdx:form-field xmlns:pdx="https://github.com/tim-riep/pdx/ns/fo/1" type="text" name="n" value="שלום"/></fo:instream-foreign-object></fo:block>`, "PDX-FO-395"},
	} {
		if _, err := layoutText(t, "", "", tc.flow); err == nil || !strings.Contains(err.Error(), tc.code) {
			t.Errorf("%s: got %v, expected %s", tc.flow, err, tc.code)
		}
	}
}
