// Adapted from hanxi/pdf-workbench (MIT). See LICENSE-PDF-Workbench.

package docconvert

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"io"
	"path"
	"strings"

	"github.com/hanxi/docconvert/internal/officeart"
	docx "github.com/hanxi/docx2pdf-go"
	"golang.org/x/image/font/sfnt"
)

func (c *OfficeConverter) renderDOCX(ctx context.Context, src io.ReaderAt, size int64, files map[string]*zip.File, dst io.Writer, report *officeReport) error {
	font := c.font
	fallbackFont, boldFont, italicFont := wordFaces()
	face, err := sfnt.Parse(font)
	if err != nil {
		return fmt.Errorf("load application font: %w", err)
	}
	fallbackFace := face
	if fallbackFont != nil {
		fallbackFace, err = sfnt.Parse(fallbackFont)
		if err != nil {
			return fmt.Errorf("load application fallback font: %w", err)
		}
	}
	vectors := make(map[string][]byte)
	vectorBudget := 128 << 20
	for name, file := range files {
		switch {
		case strings.HasPrefix(name, "word/media/"):
			vector, err := wordImage(ctx, file, font, report.warnings)
			if err != nil {
				return err
			}
			if len(vector) > vectorBudget {
				return ErrOfficeTooLarge
			}
			if len(vector) > 0 {
				vectorBudget -= len(vector)
				vectors[strings.TrimPrefix(name, "word/")] = vector
			}
		case name == "word/document.xml" ||
			(strings.HasPrefix(name, "word/") && strings.HasSuffix(name, ".xml") &&
				(strings.HasPrefix(name, "word/header") || strings.HasPrefix(name, "word/footer") ||
					name == "word/footnotes.xml" || name == "word/endnotes.xml")):
			if err := checkWordXML(ctx, file, face, fallbackFace, report.warnings); err != nil {
				return err
			}
		}
	}
	name, closeFont, err := openWordFont(font, c.fontPath)
	if err != nil {
		return err
	}
	defer closeFont()
	openStyle := func(data []byte, path string) (string, func(), error) {
		if data == nil {
			return name, func() {}, nil
		}
		return openWordFont(data, path)
	}
	fallbackName, closeFallback, err := openStyle(fallbackFont, c.fontFallbackPath)
	if err != nil {
		return fmt.Errorf("open DOCX fallback font: %w", err)
	}
	defer closeFallback()
	boldName, closeBold, err := openStyle(boldFont, wordBoldFontPath)
	if err != nil {
		return fmt.Errorf("open DOCX bold font: %w", err)
	}
	defer closeBold()
	italicName, closeItalic, err := openStyle(italicFont, wordItalicFontPath)
	if err != nil {
		return fmt.Errorf("open DOCX italic font: %w", err)
	}
	defer closeItalic()

	return docx.ConvertReaderContext(ctx, src, size, contextWriter{ctx, dst}, docx.Options{
		VectorImages:        vectors,
		FontRegular:         name,
		FontBold:            boldName,
		FontItalic:          italicName,
		FontFallback:        name,
		FontSymbol:          fallbackName,
		ResolveFont:         c.resolveDOCXFont,
		ResolveFallbackBold: func() []byte { return c.resolveSubstituteFont("notosanssc", "Bold") },
		// The renderer still draws with its fallback faces; the report only
		// tells the caller which families to install for a faithful layout.
		MissingFonts: report.addMissingFonts,
	})
}

func wordImage(ctx context.Context, file *zip.File, font []byte, warnings map[OfficeWarning]bool) ([]byte, error) {
	data, err := readFile(ctx, file, 32<<20)
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && (cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16000 || cfg.Height > 16000 ||
		cfg.Width > 16_000_000/cfg.Height) {
		return nil, ErrOfficeImageTooLarge
	}
	if err == nil {
		return nil, nil
	}
	var picture officeart.Picture
	switch strings.ToLower(path.Ext(file.Name)) {
	case ".wmf", ".emf":
		picture, err = officeart.DecodeWindowsMetafile(ctx, data, font)
	case ".pict", ".pct":
		picture, err = officeart.DecodePICT(ctx, data)
	default:
		return nil, nil
	}
	if err != nil || len(picture.Vector) == 0 {
		warnings[OfficeLayoutChanged] = true
		return nil, ctx.Err()
	}
	return picture.Vector, nil
}

func checkWordXML(ctx context.Context, file *zip.File, font, fallback *sfnt.Font, warnings map[OfficeWarning]bool) error {
	r, err := file.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	decoder := xml.NewDecoder(contextReader{ctx, r})
	var scratch sfnt.Buffer
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "anchor", "chart", "object", "pict":
			warnings[OfficeLayoutChanged] = true
		case "cols":
			for _, attr := range start.Attr {
				if attr.Name.Local == "num" && attr.Value != "1" {
					warnings[OfficeLayoutChanged] = true
				}
			}
		case "t":
			var value string
			if err := decoder.DecodeElement(&value, &start); err != nil {
				return err
			}
			if warnings[OfficeMissingGlyphs] {
				continue
			}
			// 与渲染层 rewriteMissingGlyphs 同一道规则：所有字体都没有字形、
			// 但兼容等价写法（如 ∼ → ~）可绘制时，预检不能报缺字形。
			covered := func(r rune) bool {
				glyph, err := font.GlyphIndex(&scratch, r)
				if err == nil && glyph != 0 {
					return true
				}
				glyph, err = fallback.GlyphIndex(&scratch, r)
				return err == nil && glyph != 0
			}
			for _, r := range value {
				if _, ok := docx.CompatGlyph(r, covered); covered(r) || ok {
					continue
				}
				warnings[OfficeMissingGlyphs] = true
				break
			}
		}
	}
}
