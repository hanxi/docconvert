//go:build !minimal_fonts

package docconvert

// Browser workers fetch the same bundled faces as static assets on demand.
func bundledDOCXFont(family, style string) []byte { return nil }
