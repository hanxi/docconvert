package docconvert

import (
	"bytes"
	"testing"
)

func TestOfficeSubstitutesAreIndependentOfDOCXOverrides(t *testing.T) {
	user, packaged := []byte("user"), []byte("bundled")
	converter := NewOfficeConverter(nil, "").WithOfficeFonts(func(name, style string) []byte {
		if name == "carlito" && style == "BoldItalic" {
			return user
		}
		return nil
	}).WithOfficeSubstitutes(func(name, style string) []byte {
		if name != "carlito" || style != "BoldItalic" {
			t.Fatalf("unexpected substitute request for %q %q", name, style)
		}
		return packaged
	})
	if got := converter.resolveDOCXFont("calibri", true, true); !bytes.Equal(got, user) {
		t.Errorf("DOCX override = %q, want %q", got, user)
	}
	if got := converter.resolveSubstituteFont("carlito", "BoldItalic"); !bytes.Equal(got, packaged) {
		t.Errorf("substitute = %q, want %q", got, packaged)
	}
	if got := converter.WithOfficeFonts(nil).resolveDOCXFont("calibri light", true, true); !bytes.Equal(got, packaged) {
		t.Errorf("DOCX fallback = %q, want %q", got, packaged)
	}
	if got := converter.resolveSubstituteFont("unlisted", "Regular"); got != nil {
		t.Error("unexpected substitute for unsupported family")
	}
}
