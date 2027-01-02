// Package format identifies Office files without loading renderers or fonts.
package format

import (
	"errors"
	"strings"
)

// ErrODFPassword indicates a missing or incorrect OpenDocument password.
var ErrODFPassword = errors.New("OpenDocument password required or incorrect")

// IsOfficeFormat accepts a case-insensitive extension with an optional leading dot.
func IsOfficeFormat(ext string) bool {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "doc", "docx", "xls", "xlsx", "ppt", "pptx", "odt", "ods", "odp":
		return true
	}
	return false
}
