package docconvert

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/xml"
	"io"
	"slices"
	"strings"
)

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
	if c.namedFonts != nil {
		if data := c.namedFonts(family, style); len(data) != 0 {
			return data
		}
	}
	substitute := OfficeFontSubstitute(family)
	if substitute == "" {
		return nil
	}
	if c.namedFonts != nil {
		if data := c.namedFonts(strings.ToLower(substitute), style); len(data) != 0 {
			return data
		}
	}
	return c.resolveSubstituteFont(substitute, style)
}

// DOCXFontNames inspects the document locally so browsers only request
// relevant font resources. It never reads embedded font binaries.
func DOCXFontNames(src io.ReaderAt, size int64) ([]string, error) {
	return ooxmlFontNames(src, size, "word/")
}

// PPTXFontNames finds explicit run typefaces and theme font families.
func PPTXFontNames(src io.ReaderAt, size int64) ([]string, error) {
	return ooxmlFontNames(src, size, "ppt/")
}

// XLSXFontNames finds style fonts, rich strings and chart typefaces.
// Only font attributes affect the plan, never the text of a cell.
func XLSXFontNames(src io.ReaderAt, size int64) ([]string, error) {
	return ooxmlFontNames(src, size, "xl/")
}

func ooxmlFontNames(src io.ReaderAt, size int64, prefix string) ([]string, error) {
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
