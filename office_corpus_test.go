package docconvert

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	pdftext "github.com/F31/go-pdf/text"
)

func TestOfficeCorpusConvertsSearchableOrVisiblePDF(t *testing.T) {
	font, err := os.ReadFile("testdata/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	converter := NewOfficeConverter(font, "")

	tests := []struct {
		file         string
		searchable   string
		boldCJK      string // first-page text requiring an embedded bold face
		alsoContains []string
		imageOnly    []int // one-based page numbers without searchable text
		pages        int
		sheetArtwork bool
	}{
		{file: "word2.doc", searchable: "PARTICIPANTS LIST", pages: 4},
		{file: "newsslid.doc", pages: 13, searchable: "•"},
		{file: "Word6.doc", searchable: "quick brown fox", pages: 1},
		{file: "Word95.doc", searchable: "Paragraph 2", pages: 1},
		{file: "SampleDoc.doc", searchable: "I am a test document", pages: 2},
		{file: "TestChineseProperties.doc", boldCJK: "世界雅虎", pages: 1},
		{file: "Lists.doc", searchable: "different lists", pages: 2},
		{file: "PngPicture.doc", searchable: "quick brown fox", pages: 1},
		{file: "Word6_sections2.doc", pages: 2},
		{file: "simple-table.doc", pages: 1},
		{file: "table-merges.doc", pages: 1},
		{file: "footnote.doc", pages: 1},
		{file: "FloatingPictures.doc", pages: 8},
		{file: "testEXCEL_3.xls", searchable: "California", pages: 2},
		{file: "testEXCEL_4.xls", searchable: "Examination Management Information", pages: 9},
		{file: "testEXCEL_5.xls", searchable: "$1,960.00", pages: 1},
		{file: "testEXCEL_95.xls", searchable: "$1,960.00", pages: 1},
		{file: "chinese-provinces.xls", searchable: "重庆市", pages: 1},
		{file: "StackedLine.xls", searchable: "Quarter", pages: 1},
		{file: "LogScatter.xls", searchable: "Frequency", pages: 1},
		{file: "PercentStackedArea.xls", searchable: "Quarter", pages: 1},
		{file: "BubbleChart.xls", searchable: "Volume", pages: 2},
		{file: "RadarFilled.xls", searchable: "Dimension", pages: 1},
		{file: "SampleSS.xls", searchable: "Test spreadsheet", pages: 2},
		{file: "reviews.xls", pages: 12, searchable: "Reference"},
		{file: "SimpleChart.xls", searchable: "1/1/2000", pages: 2},
		{file: "44010-TwoCharts.xls", pages: 3, alsoContains: []string{"10.0", "70.0", "Nombre de cycles"}},
		{file: "SimpleScatterChart.xls", pages: 2},
		{file: "testArraysAndTables.xls", pages: 1},
		{file: "SimpleWithImages.xls", imageOnly: []int{1, 2}, pages: 2},
		{file: "SimpleWithPrintArea.xls", searchable: "hi this is some text", pages: 1},
		{file: "PPT95.ppt", imageOnly: []int{27, 41}, pages: 42},
		{file: "SampleShow.ppt", searchable: "Title of the first slide", pages: 2},
		{file: "basic_test_ppt_file.ppt", searchable: "This is a test title", pages: 2},
		{file: "bullets.ppt", searchable: "text placeholder", pages: 2},
		{file: "pictures.ppt", imageOnly: []int{1, 2, 3, 4, 5}, pages: 5},
		{file: "PowerPoint4.pp40.ppt", searchable: "COMMUNITY ORGANISATIONS", pages: 87},
		{file: "ecdl-paris.ppt", pages: 16},
		{file: "unc-oxford.ppt", pages: 38, searchable: "Chris Rusbridge: Electronic Libraries Program (eLib)"},
		{file: "ecdl-paris2001.ppt", pages: 16, searchable: "JISC Digital Library initiatives"},
		{file: "unc-oxford2001.ppt", pages: 38, searchable: "Chris Rusbridge"},
		{file: "WithMaster.ppt", pages: 2},
		{file: "backgrounds.ppt", imageOnly: []int{1, 2, 3, 4}, pages: 4},
		{file: "table_test.ppt", imageOnly: []int{1}, pages: 1},
		{file: "bug55902-mixedFontChineseCharacters.ppt", pages: 1, searchable: "𠮟"},
		{file: "bug55030.ppt", pages: 1, boldCJK: "平抛运动的分解演示"},
		{file: "SampleDoc.docx", searchable: "I am a test document", pages: 2},
		{file: "SimpleHeadThreeColFoot.docx", searchable: "FooterMiddle", pages: 2},
		{file: "TestTableCellAlign.docx", searchable: "Top Center Bottom", pages: 1},
		{file: "RadarFilled.xlsx", searchable: "Dimension", pages: 1},
		{file: "Log2Scatter.xlsx", searchable: "Frequency", pages: 1},
		{file: "PercentStackedArea.xlsx", searchable: "Quarter", pages: 1},
		{file: "BubbleChart.xlsx", searchable: "Volume", pages: 2},
		{file: "SampleSS.xlsx", searchable: "Test spreadsheet", pages: 2},
		{file: "WithChartSheet.xlsx", searchable: "80000000", pages: 9},
		{file: "picture-and-shape-same-size.xlsx", searchable: "exact same size", pages: 1, sheetArtwork: true},
		{file: "SampleShow.pptx", searchable: "Title of the first slide", pages: 2},
		{file: "bar-chart.pptx", searchable: "4th Qtr", pages: 1},
		{file: "table-with-theme.pptx", searchable: "Abc", pages: 1},
		{file: "sample_zh.docx", boldCJK: "中文渲染测试", pages: 1},
		{file: "stress009.docx", searchable: "微型固态硬盘原理图", boldCJK: "微型固态硬盘设计方案", pages: 2},
		{file: "ComplexNumberedLists.docx", searchable: "Entry#1", pages: 1},
		{file: "headerFooter.docx", searchable: "simplefooter", pages: 1},
		{file: "NumberingWOverrides.docx", searchable: "ListFormatOverride", pages: 1},
		{file: "table_footnotes.docx", searchable: "snoska", pages: 1},
		{file: "VariousPictures.docx", searchable: "variouspictures", pages: 1},
		{file: "49156.xlsx", searchable: "Page2of2", pages: 2},
		{file: "49273.xlsx", searchable: "中文字体", alsoContains: []string{"一万二千三百二十三", "2010年3月21日星期日", "1/2"}, pages: 5},
		{file: "NumberFormatTests.xlsx", searchable: "NumberForma", pages: 8},
		{file: "ShrinkToFit.xlsx", searchable: "mustbescaled", pages: 1},
		{file: "simple-monthly-budget.xlsx", searchable: "MONTHLYINCOME", alsoContains: []string{"$4,000", "$3,500", "$500", "$3,750", "$2,336", "62%"}, pages: 1},
		{file: "stress020.xlsx", searchable: "境外贷款", boldCJK: "年泰州市", alsoContains: []string{"11月", "12月"}, pages: 3},
		{file: "WithVariousData.xlsx", searchable: "reallylongcell", pages: 1},
		{file: "54542_cropped_bitmap.pptx", imageOnly: []int{1}, pages: 1},
		{file: "backgrounds.pptx", searchable: "SolidFill", pages: 4},
		{file: "bug64693.pptx", alsoContains: []string{"新建文本文档", "1"}, searchable: "呵呵呵", pages: 1},
		{file: "layouts.pptx", alsoContains: []string{"SECTIONTITLE", "ApacheSoftwareFoundation", "10"}, searchable: "CenteredTitle", pages: 10},
		{file: "pie-chart.pptx", searchable: "PieChart", alsoContains: []string{"1st Qtr", "2nd Qtr", "3rd Qtr", "4th Qtr"}, pages: 1},
		{file: "sample_pptx_grouping_issues.pptx", imageOnly: []int{1}, pages: 1},
		{file: "shapes.pptx", imageOnly: []int{3, 6}, searchable: "LearningPPTX", pages: 6},
		{file: "smartart-simple.pptx", alsoContains: []string{"abc", "def", "ghi", "Shapesarestyledwiththeme"}, searchable: "SmartArt", pages: 1},
		{file: "WithMaster.pptx", alsoContains: []string{"ThistextcomesfromtheMasterSlide", "Footerfromthemasterslide"}, searchable: "Firstpagetitle", pages: 2},
		{file: "sample.odt", searchable: "OpenDocumentreport", alsoContains: []string{"你好", "Paper", "Total", "15"}, pages: 1},
		{file: "sample.ods", searchable: "Item", alsoContains: []string{"Count", "Paper", "Ink", "Total", "15"}, pages: 1},
		{file: "sample.odp", searchable: "OpenDocumentslides", alsoContains: []string{"Secondpage", "CUPSWeb"}, pages: 2},
		{file: "hello.ofd", searchable: "Hello, World!", pages: 1},
		{file: "multi-doc.ofd", searchable: "文档体 B", pages: 2},
		{file: "shading.ofd", searchable: "AxialShd", pages: 5},
	}

	covered := make(map[string]bool)
	for _, test := range tests {
		if covered[test.file] {
			t.Errorf("duplicate fixture %s", test.file)
		}
		covered[test.file] = true
		t.Run(test.file, func(t *testing.T) {
			ctx := t.Context()
			format := strings.TrimPrefix(filepath.Ext(test.file), ".")
			folder := "office"
			switch format {
			case "doc", "xls", "ppt":
				folder = "legacy"
			}
			path := filepath.Join("testdata", folder, test.file)
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if format == "ofd" {
				_, err = ConvertOFDWithFallbackFont(ctx, bytes.NewReader(source), int64(len(source)), &output, font)
			} else {
				_, err = converter.ConvertNamed(ctx, bytes.NewReader(source), int64(len(source)), &output, format, test.file)
			}
			if err != nil {
				t.Fatalf("convert %s: %v", test.file, err)
			}
			document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatalf("open converted PDF: %v", err)
			}
			defer document.Close()
			if document.NumPages() < 1 {
				t.Fatal("converted PDF has no pages")
			}
			if test.pages != 0 && document.NumPages() != test.pages {
				t.Errorf("expected %d pages, got %d", test.pages, document.NumPages())
			}

			var searchable strings.Builder
			for pageNumber := 0; pageNumber < document.NumPages(); pageNumber++ {
				page, err := document.Page(pageNumber)
				if err != nil {
					t.Fatalf("open PDF page %d: %v", pageNumber+1, err)
				}
				if test.sheetArtwork && pageNumber == 0 {
					display, err := page.DisplayList(ctx)
					if err != nil {
						t.Fatal(err)
					}
					shape, pictureAboveShape := false, false
					for _, item := range display.Items {
						switch item := item.(type) {
						case *displaylist.Path:
							if item.Fill != nil {
								c := item.Fill.RGBA
								shape = shape || math.Abs(c[0]-0x72/255.0) < .01 &&
									math.Abs(c[1]-0x9f/255.0) < .01 && math.Abs(c[2]-0xcf/255.0) < .01
							}
						case *displaylist.Image:
							pictureAboveShape = pictureAboveShape || shape
						}
					}
					if !pictureAboveShape {
						t.Error("expected the embedded picture painted over the blue vector shape")
					}
				}
				text, err := page.Text(ctx)
				if err != nil {
					t.Fatalf("extract PDF page %d text: %v", pageNumber+1, err)
				}
				if empty := strings.TrimSpace(text.Text) == ""; empty != slices.Contains(test.imageOnly, pageNumber+1) {
					t.Errorf("page %d: searchable text present = %v, expected image-only pages %v", pageNumber+1, !empty, test.imageOnly)
				}
				if pageNumber == 0 && test.boldCJK != "" {
					checkBoldCJK(t, page, text.Text, test.boldCJK)
				}
				if test.file == "stress020.xlsx" && pageNumber == 1 {
					checkBoldCJK(t, page, text.Text, "月份银行业金融机构存贷款")
				}
				switch test.file {
				case "testEXCEL_4.xls", "testEXCEL_5.xls", "testEXCEL_95.xls", "44010-TwoCharts.xls":
					if pageNumber == 0 {
						checkLegacySheetDecoration(t, page, test.file)
					}
				case "FloatingPictures.doc":
					checkWordPicturePage(t, page, pageNumber+1, text.Text)
				case "SimpleHeadThreeColFoot.docx":
					checkWordFooterTabs(t, page)
				case "sample_zh.docx":
					// The first grid column is 3000 twips. Redistributing
					// widths by text length reduced the gap to about 64 pt.
					left := text.Search("项目", pdftext.SearchOptions{})
					right := text.Search("说明", pdftext.SearchOptions{})
					if len(left) != 1 || len(right) != 1 {
						t.Errorf("expected one pair of table headers, got %d and %d", len(left), len(right))
					} else if width := right[0].Bounds.X0 - left[0].Bounds.X0; math.Abs(width-150) > .1 {
						t.Errorf("first table column is %.2f pt, want 150 pt", width)
					}
				case "newsslid.doc":
					// Compare the slide starts with the saved Word 2 pagination.
					titles := [...]string{"Introduction to NEWS", "Outline", "References", "What is NEWS?",
						"What is USENET", "Amazing statistics", "Controlling chaos", "How NEWS is organised",
						"Groups", "Netiquette 1", "Netiquette 2", "Netiquette 3", "NEWS readers"}
					if pageNumber >= len(titles) || !strings.Contains(text.Text, titles[pageNumber]) {
						t.Errorf("missing source heading on page %d", pageNumber+1)
					}
				}
				if test.file == "Lists.doc" && pageNumber == 0 && !strings.Contains(text.Text, "OL 2.2.3") {
					t.Error("multilevel list spilled onto the second page")
				}
				if (test.file == "BubbleChart.xls" || test.file == "BubbleChart.xlsx") && pageNumber == 1 {
					// Text extraction includes off-page copies of a clipped
					// chart. Test the painted column, including both digits.
					display, err := page.DisplayList(ctx)
					if err != nil {
						t.Fatal(err)
					}
					var visible strings.Builder
					for _, item := range display.Items {
						run, ok := item.(*displaylist.TextRun)
						if !ok || run.Clip < 0 || run.Clip >= len(display.Clips) {
							continue
						}
						left, right := visibleClipX(display.Clips[run.Clip])
						for _, glyph := range run.Glyphs {
							if glyph.Origin.X >= left-.01 && glyph.Origin.X+glyph.Advance <= right+.01 {
								visible.WriteString(glyph.Text)
							}
						}
					}
					if visible.String() != "10" {
						t.Errorf("expected one complete axis label on the second pane, got %q", visible.String())
					}
				}
				if test.file == "testEXCEL_3.xls" && pageNumber == 1 {
					for _, label := range []string{"United States", "Fresh", "Processed"} {
						if !strings.Contains(text.Text, label) {
							t.Errorf("grouped header on page 2 lost %q", label)
						}
					}
				}
				if test.file == "testEXCEL_4.xls" {
					compact := strings.Join(strings.Fields(text.Text), "")
					if pageNumber == 3 && !strings.Contains(compact, "employmentr[13]") || pageNumber == 8 && !strings.Contains(compact, "eturns.") {
						t.Errorf("split employment returns across panes on page %d", pageNumber+1)
					}
				}
				if test.file == "stress009.docx" {
					if strings.Contains(text.Text, "[image]") || !strings.Contains(text.Text, "NANDrive") {
						t.Errorf("missing header content on page %d", pageNumber+1)
					}
					display, err := page.DisplayList(ctx)
					if err != nil {
						t.Fatal(err)
					}
					headings := 0
					for _, obj := range display.Items {
						path, ok := obj.(*displaylist.Path)
						if !ok || path.Fill == nil || path.Bounds.X1-path.Bounds.X0 < 510 {
							continue
						}
						c := path.Fill.RGBA
						if math.Abs(c[0]-250.0/255) < .002 && c[0] == c[1] && c[1] == c[2] {
							headings++
						}
					}
					if headings != 2 {
						t.Errorf("page %d has %d full-width gray heading backgrounds, want 2", pageNumber+1, headings)
					}
				}
				if test.file == "VariousPictures.docx" && strings.Contains(text.Text, "[") {
					t.Errorf("picture replaced by a placeholder: %q", text.Text)
				}
				searchable.WriteString(text.Text)
			}
			extracted := searchable.String()
			expected, actual := test.searchable, extracted
			if folder == "office" {
				// PDF text extraction may infer spaces from positions, even inside a word.
				expected = strings.Join(strings.Fields(expected), "")
				actual = strings.Join(strings.Fields(actual), "")
			}
			if !strings.Contains(actual, expected) {
				t.Errorf("searchable PDF text does not contain %q; got %q", test.searchable, extracted)
			}
			for _, phrase := range test.alsoContains {
				if folder == "office" {
					phrase = strings.Join(strings.Fields(phrase), "")
				}
				if !strings.Contains(actual, phrase) {
					t.Errorf("missing %q in PDF text %q", phrase, extracted)
				}
			}

			err = RenderPDFPNGPages(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), document.NumPages(), 36, func(n int, data []byte) error {
				image, err := png.Decode(bytes.NewReader(data))
				if err != nil {
					return err
				}
				if test.file == "backgrounds.pptx" {
					// Corners are outside the foreground title, shapes, and pictures.
					r, g, b, _ := image.At(3, 3).RGBA()
					if r > 0xfaff && g > 0xfaff && b > 0xfaff {
						t.Errorf("missing slide %d background", n)
					}
				}
				if !hasVisiblePixels(image) {
					t.Errorf("PDF page %d rendered entirely white", n)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
	// Adding a printable fixture to either directory should also add its
	// expected pagination and searchable content to this test.
	for _, folder := range []string{"legacy", "office"} {
		entries, err := os.ReadDir(filepath.Join("testdata", folder))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if IsOfficeFormat(filepath.Ext(entry.Name())) {
				if !covered[entry.Name()] {
					t.Errorf("missing print expectations for %s/%s", folder, entry.Name())
				}
			}
		}
	}
}

func hasVisiblePixels(img image.Image) bool {
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if a != 0 && (r < 0xffff || g < 0xffff || b < 0xffff) {
				return true
			}
		}
	}
	return false
}

func visibleClipX(clip displaylist.Clip) (float64, float64) {
	left, right := clip.Bounds.X0, clip.Bounds.X1
	for _, parent := range clip.Intersect {
		x0, x1 := visibleClipX(parent)
		left, right = max(left, x0), min(right, x1)
	}
	return left, right
}

func checkBoldCJK(t *testing.T, page *pdf.Page, text, want string) {
	t.Helper()
	if strings.Count(text, want) != 1 {
		t.Errorf("expected one searchable copy of %q", want)
	}
	display, err := page.DisplayList(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var bold strings.Builder
	for _, item := range display.Items {
		run, ok := item.(*displaylist.TextRun)
		if !ok || run.Font == nil || !run.Font.Embedded {
			continue
		}
		name := run.Font.BaseFont
		if strings.HasSuffix(name, "doc-fb-b") || strings.HasSuffix(name, "notosanssc-Bold") {
			for _, g := range run.Glyphs {
				bold.WriteString(g.Text)
			}
		}
	}
	if !strings.Contains(bold.String(), want) {
		t.Errorf("missing embedded bold CJK text %q, got %q", want, bold.String())
	}
}

func checkLegacySheetDecoration(t *testing.T, page *pdf.Page, file string) {
	t.Helper()
	display, err := page.DisplayList(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var strokes, green, bold int
	for _, item := range display.Items {
		switch obj := item.(type) {
		case *displaylist.Path:
			if obj.Stroke != nil {
				strokes++
			}
			if obj.Fill != nil && obj.Fill.RGBA == [4]float64{.8, 1, .8, 1} {
				green++
			}
		case *displaylist.TextRun:
			if obj.Font != nil && strings.Contains(obj.Font.BaseFont, "Bold") {
				bold++
			}
		}
	}
	switch file {
	case "44010-TwoCharts.xls":
		if green != 8 || strokes < 100 || bold == 0 {
			t.Errorf("expected eight pale green cells, ruling and a bold heading, got %d fills, %d strokes, %d bold runs", green, strokes, bold)
		}
	case "testEXCEL_4.xls":
		if strokes < 100 || bold == 0 {
			t.Errorf("expected ruled table with bold headings, got %d strokes and %d bold runs", strokes, bold)
		}
	case "testEXCEL_5.xls", "testEXCEL_95.xls":
		if strokes != 4 || bold != 4 {
			t.Errorf("expected four underlined bold headings, got %d strokes and %d bold runs", strokes, bold)
		}
	}
}

func checkWordPicturePage(t *testing.T, page *pdf.Page, number int, text string) {
	t.Helper()
	switch number {
	case 2:
		if strings.Count(strings.ToLower(text), "hidden") != 2 || !strings.Contains(text, "ALL CAPS") {
			t.Errorf("unexpected visible text on page 2: %q", text)
		}
		for _, word := range []string{"shadow", "outline", "emboss", "engrave"} {
			if strings.Count(text, word) != 1 {
				t.Errorf("expected one searchable copy of %q", word)
			}
		}
		display, err := page.DisplayList(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		outlined, shaded := false, 0
		for _, item := range display.Items {
			switch item := item.(type) {
			case *displaylist.TextRun:
				if item.RenderMode == 1 {
					var run strings.Builder
					for _, g := range item.Glyphs {
						run.WriteString(g.Text)
					}
					outlined = outlined || run.String() == "outline"
				}
			case *displaylist.Path:
				if item.Fill != nil && math.Abs(item.Fill.RGBA[0]-.5) < .01 && len(item.Segments) > 5 {
					shaded++
				}
			}
		}
		// The last two words have white text on white paper. Without
		// their shaded glyph contours they would be invisible in print.
		if !outlined || shaded < len("shadowembossengrave") {
			t.Errorf("outline = %v, shaded glyphs = %d", outlined, shaded)
		}
	case 3:
		display, err := page.DisplayList(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		highlight, borders := false, 0
		for _, item := range display.Items {
			p, ok := item.(*displaylist.Path)
			if !ok {
				continue
			}
			if p.Fill != nil {
				c := p.Fill.RGBA
				if c[0] > .99 && c[1] > .99 && c[2] < .01 {
					highlight = true
				}
			}
			if p.Stroke != nil && math.Abs(p.Line.Width-.5) < .01 &&
				math.Abs(p.Bounds.X1-p.Bounds.X0-32) < 2 && math.Abs(p.Bounds.Y1-p.Bounds.Y0-14) < 2 {
				borders++
			}
		}
		if !highlight || borders != 1 {
			t.Errorf("expected a yellow highlight and one half-point character border, got highlight=%t, borders=%d", highlight, borders)
		}
	case 4:
		display, err := page.DisplayList(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var boxes []displaylist.Rect
		for _, item := range display.Items {
			if img, ok := item.(*displaylist.Image); ok {
				boxes = append(boxes, img.Bounds)
			}
		}
		if len(boxes) != 8 {
			t.Fatalf("page 4 has %d pictures, want 8", len(boxes))
		}
		if math.Abs(boxes[1].Y0-boxes[2].Y0) > .1 || math.Abs(boxes[2].Y0-boxes[3].Y0) > .1 ||
			math.Abs(boxes[1].X1-boxes[2].X0) > .1 || math.Abs(boxes[2].X1-boxes[3].X0) > .1 ||
			math.Abs(boxes[1].X0+boxes[3].X1-612) > .1 {
			t.Errorf("expected three adjacent centered pictures, got %v", boxes[1:4])
		}
	case 5:
		if !strings.Contains(text, "laborum") {
			t.Error("paragraph with inline picture split too early")
		}
	case 6:
		if !strings.Contains(text, "Foxtrot") || strings.Contains(text, "Golf") {
			t.Error("table split after the wrong row")
		}
	case 7:
		if !strings.Contains(text, "Golf") || strings.Contains(text, "Foxtrot") {
			t.Error("unexpected rows after the page break")
		}
		for _, month := range []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"} {
			if !strings.Contains(text, month) {
				t.Errorf("missing embedded spreadsheet label %s", month)
			}
		}
	}
}

func checkWordFooterTabs(t *testing.T, page *pdf.Page) {
	t.Helper()
	list, err := page.DisplayList(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var left, right float64
	var footer strings.Builder
	for _, item := range list.Items {
		run, ok := item.(*displaylist.TextRun)
		if !ok {
			continue
		}
		for _, glyph := range run.Glyphs {
			if glyph.Origin.Y < 730 || glyph.Origin.X < 240 || glyph.Origin.X > 375 {
				continue
			}
			if left == 0 {
				left = glyph.Origin.X
			}
			right = glyph.Origin.X + glyph.Advance
			footer.WriteString(glyph.Text)
		}
	}
	if math.Abs((left+right)/2-306) > .5 || strings.Join(strings.Fields(footer.String()), "") != "FooterMiddle" {
		t.Errorf("expected middle footer centered at 306 pt, got %q at %.2f..%.2f", footer.String(), left, right)
	}
}
