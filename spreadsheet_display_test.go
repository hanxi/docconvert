package docconvert

import (
	"bytes"
	"encoding/xml"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/docconvert/internal/legacyxls/biff"
	"github.com/hanxi/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func TestXLSXSavedNumberDisplay(t *testing.T) {
	for _, tc := range []struct {
		code, raw, want string
		id              int
	}{
		{"[DBNum1][$-804]General", "0", "零", 0},
		{"[DBNum1][$-804]General", "-12", "负十二", 0},
		{"[DBNum1][$-804]General", "100010001", "一亿零一万零一", 0},
		{"[DBNum1][$-804]General", "100000010", "一亿零一十", 0},
		{"[$-F800]dddd, mmmm dd, yyyy", "40258", "2010年3月21日　星期日", 0},
		{"", "0.5", "1/2", 12},
		{"", "-0.0625", "-1/16", 13},
		{`_(* #,##0_);_(* (#,##0);_(* "-"_);_(@_)`, "0", "-", 0},
	} {
		style := xlsxCellPrintStyle{font: &excelize.Font{Family: "宋体"}, numberCode: tc.code, numberID: tc.id}
		if got, ok := style.displayNumber(tc.raw, false); !ok || got != tc.want {
			t.Errorf("%s %s = %q, want %q", tc.code, tc.raw, got, tc.want)
		}
	}
	for _, raw := range []string{"NaN", "Inf", "-Inf", "1.2", "-9223372036854775808", "text"} {
		if _, ok := (xlsxCellPrintStyle{numberCode: "[DBNum1][$-804]General"}).displayNumber(raw, false); ok {
			t.Errorf("unexpected conversion of %q", raw)
		}
	}
	if _, ok := (xlsxCellPrintStyle{font: &excelize.Font{Family: "Arial"}, numberCode: "[$-F800]dddd"}).displayNumber("40258", false); ok {
		t.Error("localized a date with no Chinese locale hint")
	}
}

func TestXLSXDataBarUsesCachedRanges(t *testing.T) {
	const data = `<conditionalFormatting sqref="A1:A2"><cfRule type="dataBar"><dataBar showValue="0"><cfvo type="num" val="0"/><cfvo type="formula" val="=Income"/><color rgb="FF7FCE34"/></dataBar></cfRule></conditionalFormatting>`
	var rule sheetConditionalFormatting
	if err := xml.Unmarshal([]byte(data), &rule); err != nil {
		t.Fatal(err)
	}
	v := sheetBarValues{formats: []sheetConditionalFormatting{rule}}
	v.record(1, "2336", nil)
	v.record(1+excelize.MaxColumns, "NaN", nil)
	book := excelize.NewFile()
	defer book.Close()
	if len(v.bars(book)) != 0 {
		t.Fatal("unresolved rule must not hide cell values")
	}
	name := "INCOME"
	v.record(2, "3750", &name)
	bars := v.bars(book)
	if bar := bars[1]; len(bars) != 1 || !bar.hideValue || bar.from != 0 || bar.to != 2336.0/3750 || bar.color != [3]uint8{127, 206, 52} {
		t.Fatalf("incorrect data bars: %+v", bars)
	}
	if x, ok := v.resolve(sheetBarLimit{Type: "formula", Value: "=$B$1"}, 0, 0); !ok || x != 3750 {
		t.Errorf("absolute reference: %g, %v", x, ok)
	}
	rule.Reference = "A1:XFD1048576"
	v.formats[0] = rule
	if len(v.bars(book)) != 0 {
		t.Fatal("unbounded conditional formatting range")
	}
}

func TestXLSXShrinkAndSplitGlyphs(t *testing.T) {
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.setFont(12); err != nil {
		t.Fatal(err)
	}
	width, err := l.pdf.MeasureTextWidth("WéW")
	if err != nil {
		t.Fatal(err)
	}
	sheet := sheetPagination{l: l, scale: 1}
	cell := sheetPlacedCell{lines: []string{"WéW"}, fontSize: 12}
	if err := sheet.shrinkToFit(&cell, width/2, 12); err != nil || cell.fontSize != 6 {
		t.Fatalf("plain shrink %+v, %v", cell, err)
	}
	left, _, _, err := l.visibleSheetText("WéW", 0, 0, width*.51)
	if err != nil {
		t.Fatal(err)
	}
	right, _, _, err := l.visibleSheetText("WéW", 0, width*.51, width)
	if err != nil || left != "Wé" || right != "W" {
		t.Errorf("split a printable character: %q / %q, %v", left, right, err)
	}
	rich := sheetPlacedCell{richLines: []wordRunLine{{width: 48, size: 16, fragments: []wordRunFragment{{text: "A", size: 16, advance: 32, rise: 4}, {text: "B", size: 8, advance: 16}}}}}
	if err := sheet.shrinkToFit(&rich, 24, 12); err != nil {
		t.Fatal(err)
	}
	line := rich.richLines[0]
	if line.width != 24 || line.fragments[0].size != 8 || line.fragments[1].advance != 8 || line.fragments[0].rise != 2 {
		t.Fatalf("rich shrink: %+v", line)
	}
}

func TestXLSXMergedBordersAndCellColors(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	const sheet = "Sheet1"
	if err := book.MergeCell(sheet, "A1", "B1"); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellValue(sheet, "A1", "Black"); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellValue(sheet, "D1", "Color"); err != nil {
		t.Fatal(err)
	}
	for cell, style := range map[string]excelize.Style{
		"B1": {Border: []excelize.Border{{Type: "right", Color: "FF0000", Style: 6}}},
		"C1": {Fill: excelize.Fill{Type: "pattern", Pattern: 9, Color: []string{"00FF00"}}},
		"D1": {Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"0000FF"}}},
	} {
		id, err := book.NewStyle(&style)
		if err != nil {
			t.Fatal(err)
		}
		if err = book.SetCellStyle(sheet, cell, cell, id); err != nil {
			t.Fatal(err)
		}
	}
	buf, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	list := printLayoutTestList(t, buf.Bytes())
	var blue, red, green, black int
	for _, item := range list.Items {
		switch part := item.(type) {
		case *displaylist.Path:
			if part.Fill != nil && part.Fill.RGBA[2] > .99 && part.Fill.RGBA[0] < .01 {
				blue++
			}
			if part.Stroke != nil {
				if part.Stroke.RGBA[0] > .99 && part.Stroke.RGBA[1] < .01 {
					red++
				}
				if part.Stroke.RGBA[1] > .99 && part.Stroke.RGBA[0] < .01 {
					green++
				}
			}
		case *displaylist.TextRun:
			if part.Fill.RGBA[0]+part.Fill.RGBA[1]+part.Fill.RGBA[2] < .01 {
				black++
			}
		}
	}
	if black < 2 || red != 2 || green < 2 || blue < 1 {
		t.Errorf("unexpected fills and strokes: black text %d, double red border %d, green grid %d, blue fill %d", black, red, green, blue)
	}
}

func TestDrawingChartTitleAndLineFormatting(t *testing.T) {
	const input = `<chartSpace><chart><title><tx><rich>
	  <p><pPr><defRPr sz="1300" b="0"><latin typeface="Cambria"/></defRPr></pPr>
	  <r><rPr i="1"/><t>年度 Report</t></r></p></rich></tx></title>
	  <plotArea><lineChart>
	  <ser><spPr><ln w="25400"><solidFill><srgbClr val="C00000"/></solidFill></ln></spPr><val><numLit><pt idx="0"><v>2</v></pt></numLit></val></ser>
	  <ser><spPr><ln w="12700"><noFill/></ln></spPr><val><numLit><pt idx="0"><v>1</v></pt></numLit></val></ser>
	  </lineChart></plotArea></chart></chartSpace>`
	budget := 32
	chart, err := decodeDrawingChart(t.Context(), nil, "", []byte(input), &budget, pptTableThemeContext{})
	if err != nil {
		t.Fatal(err)
	}
	want := sheetplot.ChartFont{Family: "Cambria", Size: 13, Italic: true}
	if chart.Title != "年度 Report" || chart.TitleFont != want {
		t.Errorf("got title %q in %+v", chart.Title, chart.TitleFont)
	}
	if chartLineWidth(chart, chart.Series[0]) != 2 || chart.Series[0].Color != [3]uint8{192, 0, 0} || chartLineWidth(chart, chart.Series[1]) != 0 {
		t.Errorf("lost line width, color or noFill: %+v", chart.Series)
	}
}

func TestXLSXChartValueLabelsAndColors(t *testing.T) {
	const data = `<chartSpace><chart><plotArea><barChart><barDir val="bar"/><gapWidth val="0"/><dLbls><showVal val="1"/></dLbls>
    <ser><dPt><idx val="0"/><spPr><solidFill><srgbClr val="0066FF"/></solidFill></spPr></dPt><val><numLit><pt idx="0"><v>2336</v></pt></numLit></val></ser>
    </barChart><valAx><numFmt formatCode="&quot;$&quot;#,##0"/></valAx></plotArea><legend><legendPos val="r"/></legend></chart></chartSpace>`
	budget := 32
	chart, err := decodeDrawingChart(t.Context(), nil, "", []byte(data), &budget, pptTableThemeContext{})
	if err != nil {
		t.Fatal(err)
	}
	series := chart.Series[0]
	if chart.LegendDock != "r" || chart.BarGap == nil || *chart.BarGap != 0 || !series.ShowValue || chartNumber(series.Values[0].Number, series.ValueFormat) != "$2,336" || series.PointColors[0] != [3]uint8{0, 102, 255} {
		t.Errorf("lost chart style: %+v", chart)
	}
	if math.Abs(chartCategoryPosition(chart, 0, 4)-.875) > .001 {
		t.Error("first bar must appear at the bottom")
	}
	chart.XAxis.Reverse = true
	if chartCategoryPosition(chart, 0, 4) != .125 {
		t.Error("saved reverse bar order lost")
	}
	chart.Kind = sheetplot.ColumnChart
	if chartCategoryPosition(chart, 0, 4) != .875 {
		t.Error("reversed columns must start at the right")
	}
}

func TestXLSXFontPlanIgnoresCellContent(t *testing.T) {
	input := officeTestArchive(t, map[string]string{
		"xl/styles.xml":            `<styleSheet><fonts><font><name val="Calibri"/></font><font><name val="宋体"/></font></fonts></styleSheet>`,
		"xl/worksheets/sheet1.xml": `<worksheet><name val="Unrelated"/><c t="inlineStr"><is><r><rPr><rFont val="Cambria"/></rPr><t>Quiet</t></r></is></c></worksheet>`,
		"xl/sharedStrings.xml":     `<sst><si><r><rPr><rFont val="Calibri Light"/></rPr><t>Private</t></r></si></sst>`,
		"xl/charts/chart1.xml":     `<chart><name val="Series"/><rPr><latin typeface="Arial"/></rPr></chart>`,
	})
	names, err := XLSXFontNames(bytes.NewReader(input), int64(len(input)))
	if err != nil || !slices.Equal(names, []string{"arial", "calibri", "calibri light", "cambria", "宋体"}) {
		t.Fatalf("style font families %v, %v", names, err)
	}
}

func TestXLSXFontPlanAcrossBufferBoundary(t *testing.T) {
	start := "<worksheet><is><r><rPr>"
	padding := strings.Repeat(" ", (32<<10)-len(start)-3)
	input := officeTestArchive(t, map[string]string{
		"xl/worksheets/sheet1.xml": start + padding + `<rFont val="Cambria"/></rPr></r></is></worksheet>`,
		"xl/worksheets/sheet2.xml": "<worksheet>" + padding + padding + "</worksheet>",
	})
	names, err := XLSXFontNames(bytes.NewReader(input), int64(len(input)))
	if err != nil || !slices.Equal(names, []string{"cambria"}) {
		t.Fatalf("run straddling buffer: %v, %v", names, err)
	}
}

func TestSpreadsheetBubbleAxisReservesHiddenCoordinates(t *testing.T) {
	series := sheetplot.ChartSeries{}
	for _, row := range [][3]float64{{1, 2, 1}, {4, 4, 4}, {7, 7, 9}, {9, 5, -16}} {
		series.X = append(series.X, sheetplot.ChartValue{Number: row[0], Valid: true})
		series.Values = append(series.Values, sheetplot.ChartValue{Number: row[1], Valid: true})
		series.BubbleSizes = append(series.BubbleSizes, sheetplot.ChartValue{Number: row[2], Valid: true})
	}
	chart := sheetplot.Chart{Kind: sheetplot.BubbleChart, Series: []sheetplot.ChartSeries{series}}
	bounds, largest := chartBubbleBounds(chart)
	x, err := bounds.axis(chart.XAxis, 100, true)
	if err != nil || x.min != 0 || x.max != 10 || x.step != 1 || largest != 9 {
		t.Errorf("hidden size affected area or disappeared from axis: %+v, %g, %v", x, largest, err)
	}
	chart.Bubbles.ShowNegative = true
	_, largest = chartBubbleBounds(chart)
	if largest != 16 {
		t.Errorf("requested negative bubbles should participate in scaling: %g", largest)
	}
}

func TestLegacyHeadingBandsRequireMatchingSubheadings(t *testing.T) {
	var f biff.CellFormat
	f.Paint.Borders[biff.Bottom] = biff.Border{Style: 1, Color: 8}
	sheet := sheetPagination{rows: [][]string{{"Totals"}, {"Fresh", "Processed"}}}
	sheet.metadata.cellFormats = map[int]biff.CellFormat{1: f, 2: f}
	if got := sheet.legacyHeadingBands(); !slices.Equal(got, []cellRange{{1, 1, 2, 1}}) {
		t.Fatalf("heading band = %v", got)
	}
	sheet.metadata.cellFormats[excelize.MaxColumns+1] = biff.CellFormat{Numeric: true}
	if got := sheet.legacyHeadingBands(); len(got) != 0 {
		t.Errorf("grouped a row of numbers: %v", got)
	}
	delete(sheet.metadata.cellFormats, excelize.MaxColumns+1)
	delete(sheet.metadata.cellFormats, 2)
	if got := sheet.legacyHeadingBands(); len(got) != 0 {
		t.Errorf("grouped unrelated columns: %v", got)
	}
}
