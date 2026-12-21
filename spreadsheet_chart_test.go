package docconvert

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/docconvert/internal/sheetplot"
	"golang.org/x/image/font/gofont/goregular"
)

func TestChartDateAxisKeepsUnevenIntervalsAndCalendarTicks(t *testing.T) {
	serial := func(month time.Month, day int) float64 {
		return chartExcelSerialDay(time.Date(2024, month, day, 0, 0, 0, 0, time.UTC), true)
	}
	first, middle, last := serial(time.January, 31), serial(time.February, 29), serial(time.March, 31)
	chart := sheetplot.Chart{
		DateAxis: &sheetplot.ChartDateAxis{Major: 1, MajorUnit: sheetplot.DateMonths, Date1904: true},
		Series: []sheetplot.ChartSeries{{
			Values:     make([]sheetplot.ChartValue, 3),
			X:          []sheetplot.ChartValue{{Number: first, Valid: true}, {Number: middle, Valid: true}, {Number: last, Valid: true}},
			Categories: []string{"Jan 31", "", "Mar 31"},
		}},
	}
	scale := makeChartDateScale(chart)
	if scale == nil || scale.unit(first) != 0 || scale.unit(middle) != 29.0/60 || scale.unit(last) != 1 {
		t.Fatalf("date scale did not preserve the elapsed days: %+v", scale)
	}
	want := []chartDateTick{{first, "Jan 31"}, {middle, "2024-02-29"}, {last, "Mar 31"}}
	if got := scale.dateTicks(300); !slices.Equal(got, want) {
		t.Errorf("got ticks %+v, want %+v", got, want)
	}
	chart.DateAxis.LabelFormat = "dd mmm yyyy"
	scale = makeChartDateScale(chart)
	formatted := []chartDateTick{{first, "31 Jan 2024"}, {middle, "29 Feb 2024"}, {last, "31 Mar 2024"}}
	if got := scale.dateTicks(300); !slices.Equal(got, formatted) {
		t.Errorf("got formatted ticks %+v, want %+v", got, formatted)
	}
	chart.XAxis.Reverse = true
	chart.DateAxis.Between = true
	scale = makeChartDateScale(chart)
	if scale.unit(first) >= 1 || scale.unit(last) <= 0 || scale.unit(first) <= scale.unit(last) {
		t.Fatalf("expected reversed, inset endpoints: %+v", scale)
	}
}

func TestChartDateAxisUsesMonthAndYearCoordinates(t *testing.T) {
	for _, test := range []struct {
		name  string
		axis  sheetplot.ChartDateAxis
		dates []time.Time
		ticks []string
	}{
		{
			name: "months from the 1900 system",
			axis: sheetplot.ChartDateAxis{BaseUnit: sheetplot.DateMonths, Min: 1488, Max: 1490, FixedMin: true, FixedMax: true},
			dates: []time.Time{
				time.Date(2024, time.January, 31, 0, 0, 0, 0, time.UTC),
				time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC),
				time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC),
			},
			ticks: []string{"2024-01", "2024-02", "2024-03"},
		},
		{
			name: "years from the 1904 system",
			axis: sheetplot.ChartDateAxis{BaseUnit: sheetplot.DateYears, Date1904: true, Min: 119, Max: 121, FixedMin: true, FixedMax: true},
			dates: []time.Time{
				time.Date(2023, time.December, 31, 0, 0, 0, 0, time.UTC),
				time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC),
				time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC),
			},
			ticks: []string{"2023", "2024", "2025"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			series := sheetplot.ChartSeries{Values: make([]sheetplot.ChartValue, len(test.dates))}
			for _, date := range test.dates {
				series.X = append(series.X, sheetplot.ChartValue{Number: chartExcelSerialDay(date, test.axis.Date1904), Valid: true})
			}
			scale := makeChartDateScale(sheetplot.Chart{DateAxis: &test.axis, Series: []sheetplot.ChartSeries{series}})
			if scale == nil {
				t.Fatal("missing date scale")
			}
			for i, date := range series.X {
				if got, want := scale.pointPosition(date.Number), float64(i)/2; got != want {
					t.Errorf("date %v positioned at %g, want %g", test.dates[i], got, want)
				}
			}
			var labels []string
			for _, tick := range scale.dateTicks(300) {
				labels = append(labels, tick.label)
				if got, want := scale.tickPosition(tick.serial), float64(len(labels)-1)/2; got != want {
					t.Errorf("tick %q positioned at %g, want %g", tick.label, got, want)
				}
			}
			if !slices.Equal(labels, test.ticks) {
				t.Errorf("tick labels = %q, want %q", labels, test.ticks)
			}
		})
	}
}

func TestChartDateAxisTiltsWhenDailyLabelsCanFit(t *testing.T) {
	layout, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	scale := &chartDateScale{
		chartScale: chartScale{min: 36525.5, max: 36540.5},
		first:      36526,
		settings:   sheetplot.ChartDateAxis{Between: true, LabelFormat: "m/d/yyyy"},
	}
	for _, tc := range []struct {
		width, height  float64
		vertical, tilt bool
	}{
		{245, 150, false, true},
		{245, 40, false, false}, // keep enough height for the plot
		{600, 150, false, false},
		{245, 150, true, false},
	} {
		plan, err := layout.planChartDateTicks(scale, tc.width, tc.height, tc.vertical)
		if err != nil {
			t.Fatal(err)
		}
		if (plan.tiltHeight > 0) != tc.tilt || tc.tilt && len(plan.labels) != 15 {
			t.Errorf("axis %+v has %d labels, extra height %g", tc, len(plan.labels), plan.tiltHeight)
		}
	}
}

func TestChartDateLabelsUseReadableDisjointSlots(t *testing.T) {
	labels := []chartDateLabel{
		{text: "first", center: 3, extent: 18},
		{text: "overlaps first", center: 20, extent: 18},
		{text: "middle", center: 45, extent: 20},
		{text: "near right edge", center: 78, extent: 22},
		{text: "outside pane", center: 80, extent: 10},
	}
	slots := chartDateLabelSlots(labels, 0, 80)
	if len(slots) != 3 || slots[0].text != "first" || slots[1].text != "middle" || slots[2].text != "near right edge" {
		t.Fatalf("unexpected labels in pane: %+v", slots)
	}
	for _, slot := range slots {
		if slot.start < 0 || slot.end > 80 || slot.end-slot.start < slot.extent {
			t.Errorf("label does not fit: %+v", slot)
		}
	}
	for i := 1; i < len(slots); i++ {
		if gap := slots[i].start - slots[i-1].end; gap < chartDateLabelGap {
			t.Errorf("labels %q and %q have only %g pt between them", slots[i-1].text, slots[i].text, gap)
		}
	}
}

func TestChartCategoryLabelsWrapAndReservePlotSpace(t *testing.T) {
	converter := NewOfficeConverter(goregular.TTF, "")
	layout, err := converter.newLayout(t.Context(), map[OfficeWarning]bool{})
	if err != nil {
		t.Fatal(err)
	}
	chart := sheetplot.Chart{Kind: sheetplot.ColumnChart}
	categories := []string{"2005 / Sum of Cost", "2005 / Sum of Revenue"}
	area := chartRect{x: 10, y: 20, w: 123, h: 90}
	plot := chartRect{x: 50, y: 22, w: 80, h: 75}
	labels, reserve, err := layout.planChartCategoryLabels(chart, categories, len(categories), plot, area)
	if err != nil {
		t.Fatal(err)
	}
	if len(labels) != len(categories) || reserve < chartCategoryLineHeight {
		t.Fatalf("labels = %+v, extra height = %g", labels, reserve)
	}
	for i, label := range labels {
		if got := strings.Join(strings.Fields(strings.Join(label.lines, " ")), " "); got != categories[i] {
			t.Errorf("category %d = %q, want %q", i, got, categories[i])
		}
		if label.x < area.x || label.x+label.width > area.x+area.w || i > 0 && labels[i-1].x+labels[i-1].width > label.x {
			t.Errorf("label overlaps chart boundary or neighbor: %+v", label)
		}
	}
}

func TestBIFFChartLabelsPrintOnTheirSavedPages(t *testing.T) {
	ctx := t.Context()
	source, err := os.ReadFile("testdata/legacy/SimpleChart.xls")
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.ConvertNamed(ctx, bytes.NewReader(source), int64(len(source)), &output, "xls", "SimpleChart.xls"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	for i, label := range []string{"1/15/2000", "Series 1"} {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		list, err := page.DisplayList(ctx)
		if err != nil {
			t.Fatal(err)
		}
		visible := 0
		for _, item := range list.Items {
			run, ok := item.(*displaylist.TextRun)
			if !ok || run.Clip < 0 || run.Clip >= len(list.Clips) || len(run.Glyphs) == 0 {
				continue
			}
			var text strings.Builder
			for _, glyph := range run.Glyphs {
				text.WriteString(glyph.Text)
			}
			if text.String() != label {
				continue
			}
			first, last := run.Glyphs[0], run.Glyphs[len(run.Glyphs)-1]
			clip := list.Clips[run.Clip].Bounds
			if first.Origin.X >= clip.X0 && last.Origin.X+last.Advance <= clip.X1 {
				visible++
			}
		}
		want := 1
		if i == 0 {
			want = 2 // The date appears in both the sheet cell and the chart.
		}
		if visible != want {
			t.Errorf("page %d has %d visible copies of %q, want %d", i+1, visible, label, want)
		}
	}
}

func TestLegacyScatterChartUsesSavedRoundMarkers(t *testing.T) {
	ctx := t.Context()
	source, err := os.ReadFile("testdata/legacy/SimpleScatterChart.xls")
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if _, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(source), int64(len(source)), &output, "xls"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 2 {
		t.Fatalf("got %d pages, want embedded chart and chart sheet", document.NumPages())
	}
	isSampleColor := func(paint *displaylist.Paint) bool {
		return paint != nil && math.Abs(paint.RGBA[0]-.2) < .005 &&
			math.Abs(paint.RGBA[1]-.8) < .005 && math.Abs(paint.RGBA[2]-.8) < .005
	}
	for i := range document.NumPages() {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		list, err := page.DisplayList(ctx)
		if err != nil {
			t.Fatal(err)
		}
		vertical, horizontal := make(map[int]bool), make(map[int]bool)
		circles := 0
		leftAxis, leftPoint := math.Inf(1), math.Inf(1)
		for _, item := range list.Items {
			path, ok := item.(*displaylist.Path)
			if ok && path.Stroke != nil && len(path.Segments) == 2 && math.Abs(path.Line.Width-.25) < .01 && math.Abs(path.Stroke.RGBA[0]-192.0/255) < .005 {
				if path.Bounds.Y1-path.Bounds.Y0 > 100 {
					vertical[int(math.Round(path.Bounds.X0))] = true
					leftAxis = min(leftAxis, path.Bounds.X0)
				}
				if path.Bounds.X1-path.Bounds.X0 > 100 {
					horizontal[int(math.Round(path.Bounds.Y0))] = true
				}
			}
			if ok && path.Stroke != nil && path.Fill == nil && path.Bounds.X1-path.Bounds.X0 > 5 && path.Bounds.Y1-path.Bounds.Y0 > 5 && len(path.Segments) == 2 {
				t.Errorf("page %d: marker-only data acquired a connecting line", i+1)
			}
			if ok && len(path.Segments) >= 40 && isSampleColor(path.Fill) && isSampleColor(path.Stroke) &&
				math.Abs(path.Bounds.X1-path.Bounds.X0-5) < .1 && math.Abs(path.Bounds.Y1-path.Bounds.Y0-5) < .1 {
				circles++
				leftPoint = min(leftPoint, (path.Bounds.X0+path.Bounds.X1)/2)
				if path.Clip < 0 || path.Clip >= len(list.Clips) {
					t.Fatal("missing chart frame clip")
				}
				left, right := visibleClipX(list.Clips[path.Clip])
				if path.Bounds.X0 < left-.01 || path.Bounds.X1 > right+.01 {
					t.Errorf("page %d: marker clipped at the edge of the plot: %v in %g..%g", i+1, path.Bounds, left, right)
				}
			}
		}
		// Axis strokes coincide with the first gridlines.
		if len(vertical) != 7 || len(horizontal) != 9 {
			t.Errorf("page %d: expected 7 vertical and 9 horizontal gridline positions, got %d and %d", i+1, len(vertical), len(horizontal))
		}
		if circles != 3 || math.Abs(leftAxis-leftPoint) > .01 {
			t.Errorf("page %d: expected two 5 pt turquoise data points and one legend marker, got %d, left axis %g and first point %g", i+1, circles, leftAxis, leftPoint)
		}
	}
}

func TestScatterChartNumericAxisTicks(t *testing.T) {
	for _, test := range []struct {
		name        string
		dataMin     float64
		dataMax     float64
		zero        bool
		axis        sheetplot.ChartAxis
		first, last string
		count       int
	}{
		{name: "automatic X", dataMax: 1, first: "0", last: "1.2", count: 7},
		{name: "automatic Y", dataMin: .5, dataMax: 1.5, zero: true, first: "0", last: "1.6", count: 9},
		{name: "negative Y", dataMin: -1.5, dataMax: -.5, zero: true, first: "-1.6", last: "0", count: 9},
		{name: "explicit", dataMax: 1, axis: sheetplot.ChartAxis{Max: 2, FixedMin: true, FixedMax: true, MajorUnit: .2},
			first: "0", last: "2", count: 11},
	} {
		t.Run(test.name, func(t *testing.T) {
			scale, err := scatterChartScale(test.axis, test.dataMin, test.dataMax, test.zero)
			if err != nil {
				t.Fatal(err)
			}
			ticks := scale.ticks()
			if len(ticks) != test.count || chartTickLabel(ticks[0]) != test.first ||
				chartTickLabel(ticks[len(ticks)-1]) != test.last {
				t.Fatalf("got ticks %v, want %d from %s to %s", ticks, test.count, test.first, test.last)
			}
		})
	}
}

func TestStackedLineAndAreaUseCumulativeBands(t *testing.T) {
	values := func(a, b, c float64) []sheetplot.ChartValue {
		return []sheetplot.ChartValue{{Number: a, Valid: true}, {Number: b, Valid: true}, {Number: c, Valid: true}}
	}
	chart := sheetplot.Chart{Kind: sheetplot.LineChart, Stacked: true, Series: []sheetplot.ChartSeries{
		{Values: values(10, 15, 0)}, {Values: values(15, -5, 0)}, {Values: values(5, 10, 0)},
	}}
	plots, _, _ := chartPlotValues(chart, 3)
	if !slices.Equal(plots[1].starts, []float64{10, 15, 0}) || !slices.Equal(plots[2].ends, []float64{30, 20, 0}) {
		t.Fatalf("stacked line points should use signed totals: %+v", plots)
	}
	chart.Kind, chart.Percent = sheetplot.AreaChart, true
	plots, low, high := chartPlotValues(chart, 3)
	if low != 0 || high != 1 || math.Abs(plots[2].ends[0]-1) > 1e-10 ||
		math.Abs(plots[2].ends[1]-1) > 1e-10 || plots[2].ends[2] != 0 ||
		math.Abs(plots[2].starts[0]-5.0/6) > 1e-10 || math.Abs(plots[2].starts[1]-2.0/3) > 1e-10 {
		t.Fatalf("area bands should start at the previous cumulative share: %+v, range %g..%g", plots, low, high)
	}
	chart.Percent, chart.EmptyCells = false, "span"
	chart.Series[0].Values[1] = sheetplot.ChartValue{}
	plots, _, _ = chartPlotValues(chart, 3)
	if plots[1].starts[1] != 5 || chart.Series[0].Values[1].Valid {
		t.Fatalf("the missing contribution should be interpolated before stacking: %+v", plots)
	}
}

func TestSpreadsheetLogScatterUsesPowerTicksAndPositivePoints(t *testing.T) {
	for _, fixture := range []struct {
		path       string
		markerSize float64
	}{
		{"testdata/legacy/LogScatter.xls", 5},
		{"testdata/office/Log2Scatter.xlsx", 4},
	} {
		path := fixture.path
		t.Run(filepath.Base(path), func(t *testing.T) {
			ctx := t.Context()
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			converter := NewOfficeConverter(goregular.TTF, "")
			if _, err := converter.ConvertNamed(ctx, bytes.NewReader(source), int64(len(source)), &output, filepath.Ext(path)[1:], filepath.Base(path)); err != nil {
				t.Fatal(err)
			}
			document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer document.Close()
			page, err := document.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			list, err := page.DisplayList(ctx)
			if err != nil {
				t.Fatal(err)
			}
			labels := map[string]int{}
			var markerX, markerY []float64
			connections := 0
			var plot displaylist.Rect
			legendMarkers := 0
			for _, item := range list.Items {
				switch item := item.(type) {
				case *displaylist.TextRun:
					var text strings.Builder
					for _, glyph := range item.Glyphs {
						text.WriteString(glyph.Text)
					}
					labels[text.String()]++
					if text.String() == "Frequency response" && (item.Font == nil || !strings.Contains(item.Font.BaseFont, "Bold") || math.Abs(item.Size-18) > .1) {
						t.Errorf("expected 18 pt bold chart title, got %v at %.2f", item.Font, item.Size)
					}
				case *displaylist.Path:
					if item.Stroke != nil && item.Fill == nil && item.Bounds.X1-item.Bounds.X0 > 25 && item.Bounds.Y1-item.Bounds.Y0 > 20 && len(item.Segments) == 2 {
						connections++
						if item.Clip < 0 || item.Clip >= len(list.Clips) {
							t.Fatal("missing clip for the connecting segment")
						}
						plot = list.Clips[item.Clip].Bounds
						if strings.HasSuffix(path, ".xls") && math.Abs(item.Line.Width-2.25) > .01 {
							t.Errorf("saved wide line rendered at %.2f pt", item.Line.Width)
						}
					}
					if item.Clip >= 0 && item.Clip < len(list.Clips) && item.Fill != nil &&
						math.Abs(item.Bounds.X1-item.Bounds.X0-fixture.markerSize) < .02 &&
						math.Abs(item.Bounds.Y1-item.Bounds.Y0-fixture.markerSize) < .02 {
						// Both the legend and the data markers can extend
						// past the plot. Only the latter have centers inside.
						x := (item.Bounds.X0 + item.Bounds.X1) / 2
						if x > plot.X1+.01 {
							legendMarkers++
							continue
						}
						left, right := visibleClipX(list.Clips[item.Clip])
						if x < plot.X0-.01 || item.Bounds.X0 < left-.01 || item.Bounds.X1 > right+.01 {
							t.Errorf("out-of-range or clipped marker at %v", item.Bounds)
						}
						markerX = append(markerX, (item.Bounds.X0+item.Bounds.X1)/2)
						markerY = append(markerY, (item.Bounds.Y0+item.Bounds.Y1)/2)
					}
				case *displaylist.Image:
					t.Fatal("scatter chart was rasterized")
				}
			}
			if labels["Frequency response"] != 1 || labels["1000"] < 2 || labels["10"] == 0 {
				t.Errorf("missing searchable chart title or power ticks: %v", labels)
			}
			if strings.HasSuffix(path, ".xlsx") && (labels["4"] < 2 || labels["8"] < 2) {
				t.Errorf("base-two X ticks were lost: %v", labels)
			}
			if strings.HasSuffix(path, ".xls") && labels["1000"] < 4 {
				t.Errorf("expected 1000 in both axes and in two worksheet cells: %v", labels)
			}
			if (strings.HasSuffix(path, ".xls") && legendMarkers != 1) || (strings.HasSuffix(path, ".xlsx") && legendMarkers != 0) {
				t.Errorf("unexpected number of legend markers: %d", legendMarkers)
			}
			if connections != 3 {
				t.Errorf("expected three connecting segments between the four points, got %d", connections)
			}
			if len(markerX) != 4 {
				t.Fatalf("expected markers for only the four positive X values, got %v", markerX)
			}
			if span := markerX[3] - markerX[0]; span <= 0 || math.Abs((markerX[1]-markerX[0])/span-1.0/3) > .001 ||
				math.Abs((markerX[2]-markerX[0])/span-2.0/3) > .001 {
				t.Errorf("X markers are not logarithmically spaced: %v", markerX)
			}
			if span := markerY[3] - markerY[0]; span == 0 ||
				math.Abs((markerY[1]-markerY[0])/span-math.Log(15.0/2)/math.Log(610.0/2)) > .001 {
				t.Errorf("Y markers are not logarithmically scaled: %v", markerY)
			}
		})
	}
}

func TestSpreadsheetFilledRadarChartKeepsVectorSeriesAndLabels(t *testing.T) {
	for _, path := range []string{"testdata/legacy/RadarFilled.xls", "testdata/office/RadarFilled.xlsx"} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			checkSpreadsheetFilledRadarChart(t, path)
		})
	}
}

func TestSpreadsheetBubbleChartScalesVectorArea(t *testing.T) {
	for _, path := range []string{"testdata/legacy/BubbleChart.xls", "testdata/office/BubbleChart.xlsx"} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			ctx := t.Context()
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			converter := NewOfficeConverter(goregular.TTF, "")
			file := filepath.Base(path)
			if _, err := converter.ConvertNamed(ctx, bytes.NewReader(source), int64(len(source)), &output, filepath.Ext(path)[1:], file); err != nil {
				t.Fatal(err)
			}
			document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer document.Close()
			page, err := document.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			content, err := page.Text(ctx)
			if err != nil || !strings.Contains(content.Text, "Scaled volumes") {
				t.Fatalf("chart title must remain searchable, error: %v", err)
			}
			list, err := page.DisplayList(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var diameters []float64
			axes := 0
			for _, item := range list.Items {
				switch item := item.(type) {
				case *displaylist.Path:
					if item.Stroke != nil && len(item.Segments) == 2 && (item.Bounds.X1-item.Bounds.X0 > 100 || item.Bounds.Y1-item.Bounds.Y0 > 100) {
						axes++
					}
					if width := item.Bounds.X1 - item.Bounds.X0; item.Fill != nil && len(item.Segments) >= 48 && width > 6 {
						diameters = append(diameters, width)
					}
				case *displaylist.Image:
					t.Fatal("bubble chart was rasterized")
				}
			}
			if axes != 2 {
				t.Errorf("expected only two axes with gridlines off, got %d long lines", axes)
			}
			if len(diameters) != 3 {
				t.Fatalf("expected three visible bubbles, got %v", diameters)
			}
			for i, diameter := range diameters {
				if math.Abs(diameter/diameters[0]-float64(i+1)) > .03 {
					t.Errorf("expected diameter ratios 1:2:3 for values 1:4:9, got %v", diameters)
					break
				}
			}
		})
	}
}

func checkSpreadsheetFilledRadarChart(t *testing.T, path string) {
	t.Helper()
	ctx := t.Context()
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.ConvertNamed(ctx, bytes.NewReader(source), int64(len(source)), &output, filepath.Ext(path)[1:], filepath.Base(path)); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Speed", "Quality", "Cost", "Range", "Reliability"} {
		if strings.Count(text.Text, label) != 2 {
			t.Errorf("expected %q both in its worksheet cell and in the chart", label)
		}
	}
	if !strings.Contains(text.Text, "10") {
		t.Errorf("expected the outer radial tick label, got %q", text.Text)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var fills [][4]float64
	var legend []string
	for _, item := range list.Items {
		switch item := item.(type) {
		case *displaylist.TextRun:
			if len(fills) < 2 { // Skip the worksheet itself.
				continue
			}
			var label strings.Builder
			for _, glyph := range item.Glyphs {
				label.WriteString(glyph.Text)
			}
			if label.String() == "Baseline" || label.String() == "Updated" {
				if item.Bounds.X0 < 420 {
					t.Errorf("expected legend to the right of the plot, got %v", item.Bounds)
				}
				legend = append(legend, label.String())
			}
		case *displaylist.Path:
			// Five angular values plus the repeated starting point make
			// these fills distinct from the surrounding rectangles.
			if item.Fill != nil && len(item.Segments) >= 6 {
				fills = append(fills, item.Fill.RGBA)
			}
		case *displaylist.Image:
			t.Fatal("radar chart was rasterized")
		}
	}
	if len(fills) != 2 || fills[0][0] < fills[0][2]+.3 || fills[1][2] < fills[1][0]+.3 || fills[0][3] != 1 || fills[1][3] != 1 {
		t.Errorf("expected a solid blue polygon over red, got %v", fills)
	}
	if !slices.Equal(legend, []string{"Baseline", "Updated"}) {
		t.Errorf("unexpected legend order: %v", legend)
	}
}

func TestSpreadsheetEmbeddedChartKeepsVectorPathsAndLabels(t *testing.T) {
	ctx := t.Context()
	converter := NewOfficeConverter(goregular.TTF, "")
	layout, err := converter.newLayout(ctx, map[OfficeWarning]bool{})
	if err != nil {
		t.Fatal(err)
	}
	chart := sheetplot.Chart{Kind: sheetplot.PieChart, Title: "Fruit sales", Legend: true,
		Series: []sheetplot.ChartSeries{{Categories: []string{"Apple", "Pear"}, Values: []sheetplot.ChartValue{
			{Number: 20, Valid: true}, {Number: 30, Valid: true},
		}}}}
	if err := layout.standaloneChartWithPage(chart, nil); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := layout.write(&output); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Fruit sales", "Apple", "Pear"} {
		if !strings.Contains(text.Text, label) {
			t.Errorf("searchable PDF text misses %q", label)
		}
	}
	images, err := page.Images(ctx)
	if err != nil || len(images) != 0 {
		t.Fatalf("chart should be drawn with vector paths, images=%d error=%v", len(images), err)
	}

	var preview bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &preview, 1, 72); err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(&preview)
	if err != nil {
		t.Fatal(err)
	}
	// A point near the bottom-left of the circle's bounding box must remain
	// white. An unclosed sector can flood its bounding box in the Go preview.
	r, g, b, _ := image.At(225, 490).RGBA()
	if r != 0xffff || g != 0xffff || b != 0xffff {
		t.Fatalf("pie sector spilled outside its circle: RGB %#x %#x %#x", r, g, b)
	}
}
