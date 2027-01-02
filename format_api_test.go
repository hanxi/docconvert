package docconvert_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/hanxi/docconvert"
	"github.com/hanxi/docconvert/format"
)

func TestFormatCompatibility(t *testing.T) {
	if !errors.Is(fmt.Errorf("wrapped: %w", docconvert.ErrODFPassword), format.ErrODFPassword) {
		t.Fatal("password errors no longer share identity")
	}
	for _, ext := range []string{".PPTX", "odt", ".ODS", "odp", "..odt", "pdf"} {
		if docconvert.IsOfficeFormat(ext) != format.IsOfficeFormat(ext) {
			t.Fatal(ext)
		}
	}
}
