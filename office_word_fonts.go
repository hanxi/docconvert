package docconvert

import (
	"strings"
	"sync"
	"unicode"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/signintech/gopdf"
	"golang.org/x/image/font/sfnt"
)

type officeFont struct {
	name    string
	load    func() (*gopdf.FontContainer, error)
	metrics func() (*sfnt.Font, error)
}

func newOfficeFont(name string, data []byte) officeFont {
	return newOfficeFontLoader(name, func() ([]byte, error) { return data, nil })
}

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
	switch OfficeFontSubstitute(family) {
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
