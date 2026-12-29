package docconvert

import (
	"archive/zip"
	"bytes"
	"math"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func TestXLSXRunFamilyAndStyleOverrides(t *testing.T) {
	base := &excelize.Font{Family: "Calibri Light", Bold: true}
	var run xlsxRichRun
	if got := run.face(nil, base); got != legacydoc.CarlitoBold {
		t.Errorf("inherited bold = %v", got)
	}
	run.Style.Italic = &xlsxRunFlag{}
	run.Style.Family.Name = "Cambria"
	if got := run.face(nil, base); got != legacydoc.CaladeaBoldItalic {
		t.Errorf("overridden font and italic = %v", got)
	}
	run.Style.Bold = &xlsxRunFlag{Value: "0"}
	if got := run.face(nil, base); got != legacydoc.CaladeaItalic {
		t.Errorf("disabled bold = %v", got)
	}
	run.Style.Family.Name = "Arial"
	if got := run.face(nil, base); got != legacydoc.LiberationSansItalic {
		t.Errorf("Arial italic = %v", got)
	}
	run.Style.Family.Name = "Unknown"
	if got := run.face(nil, base); got != legacydoc.DejaVuSansOblique {
		t.Errorf("unknown italic = %v", got)
	}
}

func TestXLSXRichTextPreservesSearchableRunsAndVectorDecoration(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetColWidth("Sheet1", "A", "A", 28); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellRichText("Sheet1", "A1", []excelize.RichTextRun{
		{Text: "Bold", Font: &excelize.Font{Bold: true, Size: 14, Color: "C00000", Underline: "single"}},
		{Text: " "},
		{Text: "Small", Font: &excelize.Font{Italic: true, Size: 8, Color: "0070C0"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellValue("Sheet1", "A2", "Plain"); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellValue("Sheet1", "A4", "Cell color"); err != nil {
		t.Fatal(err)
	}
	style, err := book.NewStyle(&excelize.Style{
		Font: &excelize.Font{Color: "008000", Bold: true, Size: 11},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFFF00"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellStyle("Sheet1", "A4", "A4", style); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellValue("Sheet1", "A5", "After color"); err != nil {
		t.Fatal(err)
	}
	buffer, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(buffer.Bytes()), int64(buffer.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string)
	for _, entry := range archive.File {
		data, err := readFile(t.Context(), entry, maxText)
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name] = string(data)
	}
	const sheet = "xl/worksheets/sheet1.xml"
	const inline = `<row r="3"><c r="A3" t="inlineStr"><is><r><rPr><rFont val="Courier"/><sz val="12"/><color rgb="FF007000"/><strike/></rPr><t>Inline</t></r></is></c></row>`
	files[sheet] = strings.Replace(files[sheet], `<row r="4"`, inline+`<row r="4"`, 1)
	list := printLayoutTestList(t, officeTestArchive(t, files))
	want := map[string]struct {
		font string
		size float64
		rgb  [3]uint8
	}{
		"Bold":        {"carlito-Bold", 14, [3]uint8{192, 0, 0}},
		"Small":       {"carlito-Italic", 8, [3]uint8{0, 112, 192}},
		"Plain":       {"", 0, [3]uint8{0, 0, 0}},
		"Inline":      {"DejaVuSansMono", 12, [3]uint8{0, 112, 0}},
		"Cell color":  {"DejaVuSans-Bold", 11, [3]uint8{0, 128, 0}},
		"After color": {"", 0, [3]uint8{0, 0, 0}},
	}
	matchColor := func(p displaylist.Paint, rgb [3]uint8) bool {
		for i, channel := range rgb {
			if math.Abs(p.RGBA[i]*255-float64(channel)) > 1 {
				return false
			}
		}
		return true
	}
	var paths int
	var yellowFill bool
	baseline := make(map[string]float64)
	for _, item := range list.Items {
		switch run := item.(type) {
		case *displaylist.Path:
			if run.Fill != nil && matchColor(*run.Fill, [3]uint8{255, 255, 0}) {
				yellowFill = true
			}
			if run.Stroke != nil && (matchColor(*run.Stroke, [3]uint8{192, 0, 0}) || matchColor(*run.Stroke, [3]uint8{0, 112, 0})) {
				paths++
			}
		case *displaylist.TextRun:
			var text strings.Builder
			for _, glyph := range run.Glyphs {
				text.WriteString(glyph.Text)
			}
			label := strings.TrimSpace(text.String())
			expect, ok := want[label]
			if !ok {
				continue
			}
			baseline[label] = run.Glyphs[0].Origin.Y
			if expect.font != "" {
				var actual string
				if run.Font != nil {
					actual = run.Font.BaseFont
				}
				if !strings.HasSuffix(actual, expect.font) || math.Abs(run.Size-expect.size) > .1 {
					t.Errorf("%s has %q at %g pt, want %q at %g pt", label, actual, run.Size, expect.font, expect.size)
				}
			}
			if !matchColor(run.Fill, expect.rgb) {
				t.Errorf("%s color = %v, want %v", label, run.Fill.RGBA, expect.rgb)
			}
			delete(want, label)
		}
	}
	if !yellowFill {
		t.Error("missing yellow cell fill")
	}
	if len(want) != 0 || paths != 2 {
		t.Fatalf("missing text or vector decorations: %v, %d paths", want, paths)
	}
	if math.Abs(baseline["Bold"]-baseline["Small"]) > .01 {
		t.Errorf("mixed-size runs use different baselines: %v", baseline)
	}
}

func TestSpreadsheetOrdinaryCellFontColors(t *testing.T) {
	for _, fixture := range []struct{ path, format string }{
		{"testdata/legacy/SampleSS.xls", "xls"},
		{"testdata/office/SampleSS.xlsx", "xlsx"},
	} {
		t.Run(fixture.format, func(t *testing.T) {
			source, err := os.ReadFile(fixture.path)
			if err != nil {
				t.Fatal(err)
			}
			ctx := t.Context()
			var output bytes.Buffer
			if _, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(source), int64(len(source)), &output, fixture.format); err != nil {
				t.Fatal(err)
			}
			doc, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			if doc.NumPages() != 2 {
				t.Fatalf("got %d pages, want 2", doc.NumPages())
			}
			want := map[string][4]float64{
				"Test spreadsheet":   {0, 0, 0, 1},
				"This one is red":    {1, 0, 0, 1},
				"Start of 2nd sheet": {0, 0, 0, 1},
			}
			yellow, bold := false, false
			for i := 0; i < doc.NumPages(); i++ {
				page, err := doc.Page(i)
				if err != nil {
					t.Fatal(err)
				}
				list, err := page.DisplayList(ctx)
				if err != nil {
					t.Fatal(err)
				}
				for _, item := range list.Items {
					if path, ok := item.(*displaylist.Path); ok && i == 1 && path.Fill != nil && path.Fill.RGBA == [4]float64{1, 1, 0, 1} {
						yellow = true
					}
					run, ok := item.(*displaylist.TextRun)
					if !ok {
						continue
					}
					var text strings.Builder
					for _, glyph := range run.Glyphs {
						text.WriteString(glyph.Text)
					}
					label := strings.TrimSpace(text.String())
					if i == 1 && strings.Contains(label, "bold blue") && run.Font != nil && strings.Contains(run.Font.BaseFont, "Bold") && run.Fill.RGBA[2] > run.Fill.RGBA[0] {
						bold = true
					}
					if expected, ok := want[label]; ok {
						if run.Fill.RGBA != expected {
							t.Errorf("%q color = %v, want %v", label, run.Fill.RGBA, expected)
						}
						delete(want, label)
					}
				}
			}
			if !yellow || !bold {
				t.Errorf("missing page 2 styles, yellow fill %v bold blue %v", yellow, bold)
			}
			if len(want) != 0 {
				t.Fatalf("missing searchable text: %v", want)
			}
		})
	}
}
