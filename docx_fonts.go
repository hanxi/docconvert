package docconvert

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strings"

	"golang.org/x/image/font/sfnt"
)

// DOCXFontResolver returns immutable TrueType bytes for a normalized family and
// style. Callers may return nil to allow the bundled or general fallback.
type DOCXFontResolver func(family, style string) []byte

// MaxDOCXFontBytes bounds one font file and the total bytes a single
// conversion may pull from a resolver. Full CJK faces routinely exceed 24 MB
// (霞鹜文楷 is ~26 MB), so the budget is set well above that.
const MaxDOCXFontBytes = 48 << 20

func DOCXFontStyle(subfamily string) string {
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

func DOCXFontMetadata(data []byte) ([]string, string, error) {
	if len(data) < 4 || len(data) > MaxDOCXFontBytes || binary.BigEndian.Uint32(data) != 0x00010000 {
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
	return families, DOCXFontStyle(style), nil
}

// DOCXSubstitute returns the bundled family for a supported Office font.
func DOCXSubstitute(family string) string {
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "calibri", "calibri light", "carlito":
		return "Carlito"
	case "cambria", "caladea":
		return "Caladea"
	default:
		return ""
	}
}

// WithDOCXFonts configures named fonts before the converter is shared.
func (c *OfficeConverter) WithDOCXFonts(resolve DOCXFontResolver) *OfficeConverter {
	c.docxFonts = resolve
	return c
}

// WithOfficeSubstitutes supplies packaged substitute fonts in a browser.
// Keep this separate from user-provided DOCX fonts when composing documents.
func (c *OfficeConverter) WithOfficeSubstitutes(resolve DOCXFontResolver) *OfficeConverter {
	c.substituteFonts = resolve
	return c
}

func (c *OfficeConverter) resolveSubstituteFont(family, style string) []byte {
	substitute := DOCXSubstitute(family)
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

func (c *OfficeConverter) resolveDOCXFont(family string, bold, italic bool) []byte {
	style := "Regular"
	switch {
	case bold && italic:
		style = "BoldItalic"
	case bold:
		style = "Bold"
	case italic:
		style = "Italic"
	}
	if c.docxFonts != nil {
		if data := c.docxFonts(family, style); len(data) != 0 {
			return data
		}
	}
	substitute := DOCXSubstitute(family)
	if substitute == "" {
		return nil
	}
	if c.docxFonts != nil {
		if data := c.docxFonts(strings.ToLower(substitute), style); len(data) != 0 {
			return data
		}
	}
	return c.resolveSubstituteFont(substitute, style)
}

// DOCXFontNames inspects the document locally so browsers only request
// relevant font resources. It never reads embedded font binaries.
func DOCXFontNames(src io.ReaderAt, size int64) ([]string, error) {
	return officeFontNames(src, size, "word/")
}

// PPTXFontNames finds explicit run typefaces and theme font families.
func PPTXFontNames(src io.ReaderAt, size int64) ([]string, error) {
	return officeFontNames(src, size, "ppt/")
}

// XLSXFontNames finds style fonts, rich strings and chart typefaces.
// Only font attributes affect the plan, never the text of a cell.
func XLSXFontNames(src io.ReaderAt, size int64) ([]string, error) {
	return officeFontNames(src, size, "xl/")
}

func officeFontNames(src io.ReaderAt, size int64, prefix string) ([]string, error) {
	if size < 1 || size > maxOfficeInput {
		return nil, ErrOfficeTooLarge
	}
	archive, err := zip.NewReader(src, size)
	if err != nil {
		return nil, err
	}
	var budget uint64 = maxExpanded
	names := make(map[string]bool)
	for _, part := range archive.File {
		if !strings.HasPrefix(part.Name, prefix) || !strings.HasSuffix(part.Name, ".xml") {
			continue
		}
		var fontElement string
		if prefix == "xl/" {
			switch {
			case strings.HasPrefix(part.Name, "xl/charts/"):
				// DrawingML chart text uses typeface, like presentation text.
			case part.Name == "xl/styles.xml":
				fontElement = "name"
			case part.Name == "xl/sharedStrings.xml", strings.HasPrefix(part.Name, "xl/worksheets/"):
				fontElement = "rFont"
			default:
				continue
			}
		}
		if part.UncompressedSize64 > budget {
			return nil, ErrOfficeTooLarge
		}
		budget -= part.UncompressedSize64
		if fontElement == "rFont" && part.UncompressedSize64 > 32<<10 {
			present, err := hasRunFont(part)
			if err != nil {
				return nil, err
			}
			if !present {
				continue
			}
		}
		body, err := part.Open()
		if err != nil {
			return nil, err
		}
		err = readOfficeFontNames(body, names, fontElement)
		body.Close()
		if err != nil {
			return nil, err
		}
	}
	result := make([]string, 0, len(names))
	for name := range names {
		result = append(result, name)
	}
	slices.Sort(result)
	return result, nil
}

// Large worksheets usually have no rich text. Avoid allocating XML tokens
// for every cell during the browser font preflight. A hit still goes through
// the XML decoder, so an unrelated value cannot request a font.
func hasRunFont(part *zip.File) (bool, error) {
	src, err := part.Open()
	if err != nil {
		return false, err
	}
	defer src.Close()
	const tag = "rFont"
	r := bufio.NewReaderSize(src, 32<<10)
	for {
		chunk, err := r.Peek(r.Size())
		if bytes.Contains(chunk, []byte(tag)) {
			return true, nil
		}
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		// Keep enough bytes to catch an element name crossing a buffer.
		_, _ = r.Discard(len(chunk) - len(tag) + 1)
	}
}

func readOfficeFontNames(src io.Reader, names map[string]bool, fontElement string) error {
	dec := xml.NewDecoder(src)
	for {
		token, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		start, ok := token.(xml.StartElement)
		if !ok || (fontElement != "" && start.Name.Local != fontElement) {
			continue
		}
		for _, attr := range start.Attr {
			switch start.Name.Local {
			case "name", "rFont":
				if fontElement == "" || attr.Name.Local != "val" {
					continue
				}
			case "rFonts":
				if !slices.Contains([]string{"ascii", "hAnsi", "eastAsia", "cs"}, attr.Name.Local) {
					continue
				}
			case "font":
				if attr.Name.Local != "name" {
					continue
				}
			case "latin", "ea", "cs":
				if attr.Name.Local != "typeface" {
					continue
				}
			default:
				continue
			}
			if name := strings.ToLower(strings.TrimSpace(attr.Value)); name != "" {
				names[name] = true
				if len(names) > 1024 {
					return ErrOfficeTooLarge
				}
			}
		}
	}
}
