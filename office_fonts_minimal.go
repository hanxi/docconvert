//go:build minimal_fonts

package docconvert

import (
	"context"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/zc310/ofd/pkg/reader"
)

const minimalFonts = true

// The caller supplies the general fallback and can resolve named faces.
// Missing Office styles use the same metrics as the regular face.
var officeFonts = map[legacydoc.FontFace]officeFont{}

func wordFaces() (symbol, bold, italic []byte) {
	return nil, nil, nil
}

func bundledDOCXFont(family, style string) []byte { return nil }

// The general OFD fallback is already registered by useOFDFallback.
func useOFDKaiFallback(context.Context, *reader.Reader) error { return nil }
