//go:build !minimal_fonts

package docconvert

import (
	_ "embed"
	"errors"
	"sync"

	"codeberg.org/go-fonts/liberation/liberationmonobold"
	"codeberg.org/go-fonts/liberation/liberationmonobolditalic"
	"codeberg.org/go-fonts/liberation/liberationmonoitalic"
	"codeberg.org/go-fonts/liberation/liberationmonoregular"
	"codeberg.org/go-fonts/liberation/liberationsansbold"
	"codeberg.org/go-fonts/liberation/liberationsansbolditalic"
	"codeberg.org/go-fonts/liberation/liberationsansitalic"
	"codeberg.org/go-fonts/liberation/liberationsansregular"
	"codeberg.org/go-fonts/liberation/liberationserifbold"
	"codeberg.org/go-fonts/liberation/liberationserifbolditalic"
	"codeberg.org/go-fonts/liberation/liberationserifitalic"
	"codeberg.org/go-fonts/liberation/liberationserifregular"
	"github.com/go-fonts/dejavu/dejavusans"
	"github.com/go-fonts/dejavu/dejavusansbold"
	"github.com/go-fonts/dejavu/dejavusansboldoblique"
	"github.com/go-fonts/dejavu/dejavusansmono"
	"github.com/go-fonts/dejavu/dejavusansoblique"
	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/officefont"
)

const minimalFonts = false

func wordFaces() (symbol, bold, italic []byte) {
	return dejavusans.TTF, dejavusansbold.TTF, dejavusansoblique.TTF
}

// The font and its OFL come from google/fonts at
// 8b0a1d0f5983c89bc2b93f1b5fb55f9e252744b5.
//
//go:embed assets/NotoSansGothic-Regular.ttf
var notoSansGothic []byte

//go:embed assets/Domitian-Roman.ttf
var domitianRoman []byte

//go:embed assets/Domitian-Bold.ttf
var domitianBold []byte

//go:embed assets/Domitian-Italic.ttf
var domitianItalic []byte

//go:embed assets/Domitian-BoldItalic.ttf
var domitianBoldItalic []byte

//go:embed assets/HerosCondensed-Regular.ttf
var herosCondensed []byte

//go:embed assets/HerosCondensed-Bold.ttf
var herosCondensedBold []byte

//go:embed assets/HerosCondensed-Italic.ttf
var herosCondensedItalic []byte

//go:embed assets/HerosCondensed-BoldItalic.ttf
var herosCondensedBoldItalic []byte

// Regular glyph subset from Noto Sans CJK JP 2.004 at
// 165c01b46ea533872e002e0785ff17e44f6d97d8, excluding Noto Sans SC's cmap.
//
//go:embed assets/CUPSWebCJKFallback-Regular.ttf.gz
var cjkFallbackGzip []byte

var officeFonts = map[legacydoc.FontFace]officeFont{
	legacydoc.DejaVuSans:               newOfficeFont("DejaVuSans", dejavusans.TTF),
	legacydoc.DejaVuSansBold:           newOfficeFont("DejaVuSans-Bold", dejavusansbold.TTF),
	legacydoc.DejaVuSansOblique:        newOfficeFont("DejaVuSans-Oblique", dejavusansoblique.TTF),
	legacydoc.DejaVuSansBoldOblique:    newOfficeFont("DejaVuSans-BoldOblique", dejavusansboldoblique.TTF),
	legacydoc.DejaVuSansMono:           newOfficeFont("DejaVuSansMono", dejavusansmono.TTF),
	legacydoc.NotoSansGothic:           newOfficeFont("NotoSansGothic", notoSansGothic),
	legacydoc.DomitianRoman:            newOfficeFont("DomitianTT-Roman", domitianRoman),
	legacydoc.DomitianBold:             newOfficeFont("DomitianTT-Bold", domitianBold),
	legacydoc.DomitianItalic:           newOfficeFont("DomitianTT-Italic", domitianItalic),
	legacydoc.DomitianBoldItalic:       newOfficeFont("DomitianTT-BoldItalic", domitianBoldItalic),
	legacydoc.HerosCondensed:           newOfficeFont("HerosTTCondensed-Regular", herosCondensed),
	legacydoc.HerosCondensedBold:       newOfficeFont("HerosTTCondensed-Bold", herosCondensedBold),
	legacydoc.HerosCondensedItalic:     newOfficeFont("HerosTTCondensed-Italic", herosCondensedItalic),
	legacydoc.HerosCondensedBoldItalic: newOfficeFont("HerosTTCondensed-BoldItalic", herosCondensedBoldItalic),
	legacydoc.CJKFallback:              newOfficeFontLoader("CUPSWebCJKFallback-Regular", loadCJKFallback),

	legacydoc.LiberationSerif:           newOfficeFont("LiberationSerif", liberationserifregular.TTF),
	legacydoc.LiberationSerifBold:       newOfficeFont("LiberationSerif-Bold", liberationserifbold.TTF),
	legacydoc.LiberationSerifItalic:     newOfficeFont("LiberationSerif-Italic", liberationserifitalic.TTF),
	legacydoc.LiberationSerifBoldItalic: newOfficeFont("LiberationSerif-BoldItalic", liberationserifbolditalic.TTF),

	legacydoc.LiberationMono:           newOfficeFont("LiberationMono", liberationmonoregular.TTF),
	legacydoc.LiberationMonoBold:       newOfficeFont("LiberationMono-Bold", liberationmonobold.TTF),
	legacydoc.LiberationMonoItalic:     newOfficeFont("LiberationMono-Italic", liberationmonoitalic.TTF),
	legacydoc.LiberationMonoBoldItalic: newOfficeFont("LiberationMono-BoldItalic", liberationmonobolditalic.TTF),

	legacydoc.LiberationSans:           newOfficeFont("LiberationSans", liberationsansregular.TTF),
	legacydoc.LiberationSansBold:       newOfficeFont("LiberationSans-Bold", liberationsansbold.TTF),
	legacydoc.LiberationSansItalic:     newOfficeFont("LiberationSans-Italic", liberationsansitalic.TTF),
	legacydoc.LiberationSansBoldItalic: newOfficeFont("LiberationSans-BoldItalic", liberationsansbolditalic.TTF),
}

var loadCJKFallback = sync.OnceValues(func() ([]byte, error) {
	font := officefont.Unpack(cjkFallbackGzip)
	if font == nil {
		return nil, errors.New("invalid bundled CJK fallback")
	}
	return font, nil
})
