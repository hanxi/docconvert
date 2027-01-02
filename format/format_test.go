package format

import "testing"

func TestOfficeExtensions(t *testing.T) {
	for _, ext := range []string{"doc", ".DOCX", "xls", ".Xlsx", "ppt", "pptx", ".ODT", "ods", "odp"} {
		if !IsOfficeFormat(ext) {
			t.Errorf("rejected %q", ext)
		}
	}
	for _, ext := range []string{"", "..doc", "file.doc", "pdf", "ofd", "odg", "pptx "} {
		if IsOfficeFormat(ext) {
			t.Errorf("accepted %q", ext)
		}
	}
}
