package docconvert

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/hanxi/docconvert/internal/legacyxls"
	"github.com/hanxi/docconvert/internal/odf"
	"github.com/signintech/gopdf"
)

const (
	maxOfficeInput = 64 << 20
	maxExpanded    = 128 << 20
	maxText        = 4 << 20
)

var (
	ErrOfficeTooLarge        = errors.New("office document exceeds conversion limits")
	ErrOfficeImageTooLarge   = errors.New("office image exceeds conversion limits")
	ErrInvalidOfficeDocument = errors.New("invalid office document")
	ErrInvalidOfficeImage    = errors.New("invalid office image")
	ErrUnsupportedOffice     = errors.New("unsupported office format")
)

type OfficeWarning string

const (
	OfficeLayoutChanged        OfficeWarning = "layout_changed"
	OfficeMissingFormulaResult OfficeWarning = "missing_formula_result"
	OfficeExternalImages       OfficeWarning = "external_images"
	OfficeMissingGlyphs        OfficeWarning = "missing_glyphs"
	// OfficeMissingFonts marks a conversion whose document declared font
	// families no resolver could supply. The PDF is still usable — the
	// renderer falls back to its own faces — but line breaks and page
	// counts can differ from the original, so callers usually offer the
	// user a way to install the fonts and convert again.
	OfficeMissingFonts OfficeWarning = "missing_fonts"
)

// officeReport collects what a conversion could not reproduce faithfully.
type officeReport struct {
	warnings map[OfficeWarning]bool
	// missingFonts lists the document-declared families the DOCX renderer
	// could not resolve, deduplicated and in first-seen order.
	missingFonts []string
}

func newOfficeReport() *officeReport {
	return &officeReport{warnings: make(map[OfficeWarning]bool)}
}

func (r *officeReport) addMissingFonts(families []string) {
	for _, family := range families {
		if family != "" && !slices.Contains(r.missingFonts, family) {
			r.missingFonts = append(r.missingFonts, family)
		}
	}
	if len(r.missingFonts) > 0 {
		r.warnings[OfficeMissingFonts] = true
	}
}

func (r *officeReport) result() []OfficeWarning {
	var result []OfficeWarning
	for _, warning := range []OfficeWarning{OfficeLayoutChanged, OfficeMissingFormulaResult, OfficeExternalImages, OfficeMissingGlyphs, OfficeMissingFonts} {
		if r.warnings[warning] {
			result = append(result, warning)
		}
	}
	return result
}

// OfficeConverter shares font data across PDF conversions. Keep font immutable.
// For DOCX, fontPath names the same font when the caller already has a file or
// has exposed a read-only font in a browser worker's filesystem.
type OfficeConverter struct {
	font             []byte
	fontPath         string
	fontFallbackPath string
	loadFont         func() (*gopdf.FontContainer, error)
	namedFonts       OfficeFontResolver
	glyphFamilies    func() []string
	reportGlyphs     func(string)
	substituteFonts  OfficeFontResolver
}

func NewOfficeConverter(font []byte, fontPath string) *OfficeConverter {
	return &OfficeConverter{
		font:     font,
		fontPath: fontPath,
		loadFont: sync.OnceValues(func() (*gopdf.FontContainer, error) {
			container := new(gopdf.FontContainer)
			if err := container.AddTTFFontData("workbench", font); err != nil {
				return nil, fmt.Errorf("load office font: %w", err)
			}
			return container, nil
		}),
	}
}

// NewOfficeConverterWithFallbackFontPath configures the path where the
// bundled fallback font is available to the DOCX renderer. Native callers can
// use NewOfficeConverter, which creates a temporary font file as needed.
func NewOfficeConverterWithFallbackFontPath(font []byte, fontPath, fallbackPath string) *OfficeConverter {
	converter := NewOfficeConverter(font, fontPath)
	converter.fontFallbackPath = fallbackPath
	return converter
}

// Convert writes an Office document as PDF. It reports known layout or
// content changes so callers can preview the result before printing. On error
// discard the destination, which may contain a partial PDF.
func (c *OfficeConverter) Convert(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, format string) ([]OfficeWarning, error) {
	return c.ConvertNamed(ctx, src, size, dst, format, "")
}

// ConvertNamed also makes the original file name available to printable fields.
// Only the base name is used. filename is never used to open a file.
func (c *OfficeConverter) ConvertNamed(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, format, filename string) ([]OfficeWarning, error) {
	warnings, _, err := c.ConvertNamedReport(ctx, src, size, dst, format, filename)
	return warnings, err
}

// ConvertNamedReport is ConvertNamed plus the font families the document
// declared and no resolver could supply. Callers that can install fonts — a
// print server offering a one-click download, say — use the names to tell the
// user exactly what to add before converting again. The names are empty for
// formats other than DOCX.
func (c *OfficeConverter) ConvertNamedReport(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, format, filename string) ([]OfficeWarning, []string, error) {
	return c.ConvertWithOptions(ctx, src, size, dst, OfficeOptions{Format: format, Filename: filename})
}

// IsOfficeFormat is shared by upload filters, the CLI, and composition.
// format may include the leading period of a filename extension.
func IsOfficeFormat(format string) bool {
	return isOfficeFormat(strings.ToLower(strings.TrimPrefix(format, ".")))
}

func isOfficeFormat(format string) bool {
	switch format {
	case "doc", "docx", "xls", "xlsx", "ppt", "pptx":
		return true
	}
	return odf.Supports(format)
}

// OfficeOptions describes one conversion, including the original display name.
type OfficeOptions struct {
	Format   string
	Filename string
	ODF      ODFOptions
}

// ConvertWithOptions renders a single document and reports fidelity warnings and missing fonts.
func (c *OfficeConverter) ConvertWithOptions(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, options OfficeOptions) ([]OfficeWarning, []string, error) {
	format, filename := options.Format, options.Filename
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if size <= 0 {
		return nil, nil, ErrInvalidOfficeDocument
	}
	if size > maxOfficeInput {
		return nil, nil, ErrOfficeTooLarge
	}

	format = strings.ToLower(strings.TrimPrefix(format, "."))
	if !isOfficeFormat(format) {
		return nil, nil, ErrUnsupportedOffice
	}
	var legacyWorkbook *legacyxls.Workbook
	if format == "xls" || format == "doc" || format == "ppt" {
		content, err := io.ReadAll(contextReader{ctx, io.NewSectionReader(src, 0, size)})
		if err != nil {
			return nil, nil, err
		}
		if format == "doc" || format == "ppt" {
			warnings, err := c.convertLegacyDocument(ctx, content, dst, format, filename)
			return warnings, nil, err
		}
		legacyWorkbook, err = legacyxls.Convert(ctx, content)
		if err != nil {
			return nil, nil, err
		}
		size = int64(legacyWorkbook.Cells.Len())
		src = bytes.NewReader(legacyWorkbook.Cells.Bytes())
		format = "xlsx"
	}
	files, err := checkedArchive(src, size)
	if err != nil {
		return nil, nil, err
	}
	filename = path.Base(strings.ReplaceAll(filename, "\\", "/"))
	if filename == "." || filename == "/" || filename == ".." {
		filename = ""
	}
	report := newOfficeReport()
	switch format {
	case "odt", "ods", "odp":
		err = odfError(c.renderODF(ctx, files, dst, format, filename, options.ODF, report))
	case "docx":
		if files["word/document.xml"] == nil {
			return nil, nil, ErrInvalidOfficeDocument
		}
		err = c.renderDOCX(ctx, src, size, files, dst, report)
	case "xlsx":
		err = c.renderXLSX(ctx, src, size, files, "", filename, dst, report.warnings, legacyWorkbook)
	case "pptx":
		err = c.renderPPTX(ctx, src, size, files, dst, report.warnings)
	}
	if err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return report.result(), report.missingFonts, nil
}
