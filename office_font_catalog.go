package docconvert

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/legacyppt"
	"github.com/hanxi/docconvert/internal/legacyxls"
	"github.com/hanxi/docconvert/internal/odf"
	"golang.org/x/image/font/sfnt"
)

// OfficeFontNames inspects the source locally so that the browser only
// requests relevant catalog fonts. The caller owns data and the password.
func OfficeFontNames(ctx context.Context, data []byte, options OfficeOptions) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > maxOfficeInput {
		return nil, ErrOfficeTooLarge
	}
	r := bytes.NewReader(data)
	format := strings.ToLower(strings.TrimPrefix(options.Format, "."))
	switch format {
	case "doc":
		return legacydoc.FontNames(data), nil
	case "xls":
		return legacyxls.FontNames(data), nil
	case "ppt":
		return legacyppt.FontNames(data), nil
	case "docx":
		return DOCXFontNames(r, r.Size())
	case "xlsx":
		return XLSXFontNames(r, r.Size())
	case "pptx":
		return PPTXFontNames(r, r.Size())
	}
	if odf.Supports(format) {
		return odfFontNames(ctx, r, r.Size(), format, options.ODF.Password)
	}
	return nil, ErrUnsupportedOffice
}

// OfficeFontResolver returns immutable TrueType bytes for a normalized family and
// style. Callers may return nil to allow the bundled or general fallback.
type OfficeFontResolver func(family, style string) []byte

// MaxOfficeFontBytes bounds one font file and the total bytes a single
// conversion may pull from a resolver. Full CJK faces routinely exceed 24 MB
// (霞鹜文楷 is ~26 MB), so the budget is set well above that.
const MaxOfficeFontBytes = 48 << 20

func OfficeFontStyle(subfamily string) string {
	name := strings.ToLower(subfamily)
	bold := strings.Contains(name, "bold") || strings.Contains(name, "black")
	italic := strings.Contains(name, "italic") || strings.Contains(name, "oblique")
	switch {
	case bold && italic:
		return "BoldItalic"
	case bold:
		return "Bold"
	case italic:
		return "Italic"
	default:
		return "Regular"
	}
}

func OfficeFontMetadata(data []byte) ([]string, string, error) {
	if len(data) < 4 || len(data) > MaxOfficeFontBytes || binary.BigEndian.Uint32(data) != 0x00010000 {
		return nil, "", fmt.Errorf("expected a supported TrueType font")
	}
	face, err := sfnt.Parse(data)
	if err != nil {
		return nil, "", err
	}
	var families []string
	for _, id := range []sfnt.NameID{sfnt.NameIDFamily, sfnt.NameIDTypographicFamily, sfnt.NameIDFull, sfnt.NameIDPostScript} {
		value, _ := face.Name(nil, id)
		name := strings.ToLower(strings.TrimSpace(value))
		if name != "" && !slices.Contains(families, name) {
			families = append(families, name)
		}
	}
	if len(families) == 0 {
		return nil, "", fmt.Errorf("TrueType font has no family name")
	}
	style, err := face.Name(nil, sfnt.NameIDTypographicSubfamily)
	if err != nil {
		style, _ = face.Name(nil, sfnt.NameIDSubfamily)
	}
	return families, OfficeFontStyle(style), nil
}

// OfficeFontSubstitute returns the bundled family for a supported Office font.
func OfficeFontSubstitute(family string) string {
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "calibri", "calibri light", "carlito":
		return "Carlito"
	case "cambria", "caladea":
		return "Caladea"
	default:
		return ""
	}
}

// WithOfficeFonts configures named fonts before the converter is shared.
func (c *OfficeConverter) WithOfficeFonts(resolve OfficeFontResolver) *OfficeConverter {
	c.namedFonts = resolve
	return c
}

// WithOfficeSubstitutes supplies packaged substitute fonts in a browser.
// Keep this separate from user-provided document fonts when composing documents.
func (c *OfficeConverter) WithOfficeSubstitutes(resolve OfficeFontResolver) *OfficeConverter {
	c.substituteFonts = resolve
	return c
}

func (c *OfficeConverter) resolveSubstituteFont(family, style string) []byte {
	substitute := OfficeFontSubstitute(family)
	if family == "notosanssc" && style == "Bold" {
		substitute = "NotoSansSC"
	}
	if substitute == "" {
		return nil
	}
	if c.substituteFonts != nil {
		if data := c.substituteFonts(strings.ToLower(substitute), style); len(data) != 0 {
			return data
		}
	}
	return bundledDOCXFont(substitute, style)
}
