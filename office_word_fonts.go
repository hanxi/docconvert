package docconvert

import (
	_ "embed"
	"errors"
	"strings"
	"sync"
	"unicode"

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
	"github.com/signintech/gopdf"
	"golang.org/x/image/font/sfnt"
)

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

type officeFont struct {
	name    string
	load    func() (*gopdf.FontContainer, error)
	metrics func() (*sfnt.Font, error)
}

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

func newOfficeFont(name string, data []byte) officeFont {
	return newOfficeFontLoader(name, func() ([]byte, error) { return data, nil })
}

var loadCJKFallback = sync.OnceValues(func() ([]byte, error) {
	font := officefont.Unpack(cjkFallbackGzip)
	if font == nil {
		return nil, errors.New("invalid bundled CJK fallback")
	}
	return font, nil
})

func newOfficeFontLoader(name string, data func() ([]byte, error)) officeFont {
	return officeFont{
		name: name,
		load: sync.OnceValues(func() (*gopdf.FontContainer, error) {
			raw, err := data()
			if err != nil {
				return nil, err
			}
			font := new(gopdf.FontContainer)
			if err := font.AddTTFFontData(name, raw); err != nil {
				return nil, err
			}
			return font, nil
		}),
		metrics: sync.OnceValues(func() (*sfnt.Font, error) {
			raw, err := data()
			if err != nil {
				return nil, err
			}
			return sfnt.Parse(raw)
		}),
	}
}

// Use the same faces for spreadsheet and slide text, including rich runs.
// Each family has four adjacent variants in regular, bold, italic, bold italic order.
func officeTextFace(family string, bold, italic bool) legacydoc.FontFace {
	var variant legacydoc.FontFace
	if bold {
		variant |= 1
	}
	if italic {
		variant |= 2
	}
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "arial", "arial mt", "helvetica", "liberation sans":
		return legacydoc.LiberationSans + variant
	case "times new roman", "liberation serif":
		return legacydoc.LiberationSerif + variant
	case "ms sans serif", "dejavu sans", "verdana":
		if variant == 0 {
			return legacydoc.DejaVuSans
		}
	case "courier new", "liberation mono":
		return legacydoc.LiberationMono + variant
	}
	switch DOCXSubstitute(family) {
	case "Carlito":
		return legacydoc.Carlito + variant
	case "Caladea":
		return legacydoc.Caladea + variant
	}
	return [...]legacydoc.FontFace{legacydoc.DefaultFont, legacydoc.DejaVuSansBold, legacydoc.DejaVuSansOblique, legacydoc.DejaVuSansBoldOblique}[variant]
}

func (l *layout) setWordFont(face legacydoc.FontFace, size float64) error {
	source, ok := l.officeFace(face)
	if !ok {
		return l.setFont(size)
	}
	name := source.name
	if !l.wordFonts[name] {
		font, err := source.load()
		if err != nil {
			return err
		}
		if err := l.pdf.AddTTFFontFromFontContainer(name, font); err != nil {
			return err
		}
		if l.wordFonts == nil {
			l.wordFonts = make(map[string]bool)
		}
		l.wordFonts[name] = true
	}
	return l.setTextFont(name, size)
}

func (l *layout) officeFontMetrics(face legacydoc.FontFace) (*sfnt.Font, error) {
	if source, ok := l.officeFace(face); ok {
		return source.metrics()
	}
	if l.fontMetrics == nil {
		metrics, err := sfnt.Parse(l.fontData)
		if err != nil {
			return nil, err
		}
		l.fontMetrics = metrics
	}
	return l.fontMetrics, nil
}

func hasGothicText(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Gothic, r) })
}

// Keep CJK characters in a bold run at the requested weight. Only load
// the extra face if the preferred font actually lacks a matching glyph.
func (l *layout) useBoldCJK(face legacydoc.FontFace, r rune) bool {
	if !face.Bold() || !(unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) ||
		r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef) {
		return false
	}
	font, ok := l.officeFace(legacydoc.NotoSansSCBold)
	if !ok {
		return false
	}
	faceData, err := font.metrics()
	if err != nil {
		return false
	}
	glyph, err := faceData.GlyphIndex(nil, r)
	return err == nil && glyph != 0
}

func (l *layout) appendWordText(body *wordRunBuilder, text string, points float64, preferred legacydoc.FontFace) error {
	if err := l.setWordFont(preferred, points); err != nil {
		return err
	}
	start := 0
	face := preferred
	for offset, r := range text {
		selected := preferred
		if exists, _ := l.pdf.IsCurrFontContainGlyph(r); !exists {
			if l.useBoldCJK(preferred, r) {
				selected = legacydoc.NotoSansSCBold
			} else if fallback, supported := l.officeGlyphFallback(r); supported {
				selected = fallback
			} else if preferred != legacydoc.DefaultFont {
				selected = legacydoc.DefaultFont
			}
		}
		if selected == face {
			continue
		}
		if offset > start {
			if err := l.setWordFont(face, points); err != nil {
				return err
			}
			if err := body.append(l.printableOfficeText(text[start:offset]), points, 0, face); err != nil {
				return err
			}
			if err := l.setWordFont(preferred, points); err != nil {
				return err
			}
		}
		start, face = offset, selected
	}
	if err := l.setWordFont(face, points); err != nil {
		return err
	}
	return body.append(l.printableOfficeText(text[start:]), points, 0, face)
}

// Load packaged substitutes lazily, once per conversion and style. All
// Office text paths measure and draw with the same resolved face.
func (l *layout) officeFace(face legacydoc.FontFace) (officeFont, bool) {
	if font, ok := officeFonts[face]; ok {
		return font, true
	}
	if font, ok := l.substituteFonts[face]; ok {
		return font, true
	}
	var family string
	var variant, fallback legacydoc.FontFace
	switch {
	case face == legacydoc.NotoSansSCBold:
		family, variant = "notosanssc", 1
	case face >= legacydoc.Carlito && face <= legacydoc.CarlitoBoldItalic:
		family, variant, fallback = "carlito", face-legacydoc.Carlito, legacydoc.LiberationSans
	case face >= legacydoc.Caladea && face <= legacydoc.CaladeaBoldItalic:
		family, variant, fallback = "caladea", face-legacydoc.Caladea, legacydoc.LiberationSerif
	default:
		return officeFont{}, false
	}
	var font officeFont
	if fallback != legacydoc.DefaultFont {
		font = officeFonts[fallback+variant]
	}
	if l.resolveFont != nil {
		style := [...]string{"Regular", "Bold", "Italic", "BoldItalic"}[variant]
		if raw := l.resolveFont(family, style); len(raw) != 0 {
			font = newOfficeFont(family+"-"+style, raw)
		}
	}
	if font.load == nil {
		return officeFont{}, false
	}
	if l.substituteFonts == nil {
		l.substituteFonts = make(map[legacydoc.FontFace]officeFont)
	}
	l.substituteFonts[face] = font
	return font, true
}
