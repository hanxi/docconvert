package docconvert

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/legacyxls"
	"github.com/hanxi/docconvert/internal/sheetplot"
	"github.com/hanxi/docconvert/internal/slidegeom"
	"github.com/signintech/gopdf"
)

type chartRect struct{ x, y, w, h float64 }
type chartLabelBounds struct{ left, right float64 }

func drawingCells(a *sheetplot.ChartAnchor) cellRange {
	right, bottom := a.Right, a.Bottom
	if a.RightFraction == 0 {
		right--
	}
	if a.BottomFraction == 0 {
		bottom--
	}
	return cellRange{a.Left, a.Top, right, bottom}
}

func interpolateCell(boundaries []float64, index, fraction, denominator int) float64 {
	start := boundaries[index]
	if fraction == 0 {
		return start
	}
	return start + (boundaries[index+1]-start)*float64(fraction)/float64(denominator)
}

type sheetChartMargins struct {
	Left   float64 `xml:"left,attr"`
	Right  float64 `xml:"right,attr"`
	Top    float64 `xml:"top,attr"`
	Bottom float64 `xml:"bottom,attr"`
}

type sheetChartPage struct {
	Paper       *int               `xml:"paperSize,attr"`
	Orientation string             `xml:"orientation,attr"`
	Margins     *sheetChartMargins `xml:"-"`
	Position    *slidegeom.Point   `xml:"-"`
}

func legacyChartPage(settings legacyxls.ChartPrintSettings) *sheetChartPage {
	page := &sheetChartPage{Paper: settings.Paper, Orientation: settings.Orientation}
	if _, _, err := spreadsheetPaper(page.Paper); err != nil {
		page.Paper = nil // Keep the default for printer-specific paper codes.
	}
	if page.Orientation == "" {
		page.Orientation = "landscape"
	}
	defaultMargin := margin / 72.0
	margins := &sheetChartMargins{Left: defaultMargin, Right: defaultMargin, Top: defaultMargin, Bottom: defaultMargin}
	for i, side := range []*float64{&margins.Left, &margins.Right, &margins.Top, &margins.Bottom} {
		if saved := settings.Margins[i]; saved != nil {
			*side = *saved
		}
	}
	page.Margins = margins
	return page
}

func (l *layout) standaloneChartWithPage(chart sheetplot.Chart, page *sheetChartPage) error {
	l.width, l.height = pageHeight, pageWidth
	l.left, l.right, l.top, l.bottom = margin, margin, margin, margin
	if page != nil {
		width, height, err := spreadsheetPaper(page.Paper)
		if err != nil {
			return err
		}
		if page.Orientation == "landscape" {
			width, height = height, width
		}
		l.width, l.height = width, height
		if margins := page.Margins; margins != nil {
			l.left, l.right, l.top, l.bottom = margins.Left*72, margins.Right*72, margins.Top*72, margins.Bottom*72
		}
	}
	if l.left < 0 || l.right < 0 || l.top < 0 || l.bottom < 0 ||
		!(l.left+l.right < l.width && l.top+l.bottom < l.height) {
		return ErrInvalidOfficeDocument
	}
	if err := l.page(); err != nil {
		return err
	}
	frame := chartRect{l.left, l.top, l.width - l.left - l.right, l.height - l.top - l.bottom}
	scale := 1.0
	if chart.Width > 0 && chart.Height > 0 {
		if page != nil && page.Position != nil {
			x, y := page.Position.X, page.Position.Y
			scale = min(frame.w/(x+chart.Width), frame.h/(y+chart.Height))
			frame.x, frame.y = frame.x+x*scale, frame.y+y*scale
			frame.w, frame.h = chart.Width*scale, chart.Height*scale
		} else {
			scale = min(frame.w/chart.Width, frame.h/chart.Height)
			w, h := chart.Width*scale, chart.Height*scale
			frame.x, frame.y = frame.x+(frame.w-w)/2, frame.y+(frame.h-h)/2
			frame.w, frame.h = w, h
		}
	}
	return l.sheetChart(chart, frame, scale, chartLabelBounds{frame.x, frame.x + frame.w})
}

var sheetChartPalette = [][3]uint8{
	{68, 114, 196}, {237, 125, 49}, {112, 173, 71}, {165, 165, 165},
	{255, 192, 0}, {91, 155, 213}, {112, 48, 160}, {192, 80, 77},
}

func (l *layout) clipChart(r chartRect) {
	l.pdf.ClipPolygon([]gopdf.Point{{X: r.x, Y: r.y}, {X: r.x + r.w, Y: r.y},
		{X: r.x + r.w, Y: r.y + r.h}, {X: r.x, Y: r.y + r.h}})
}

func (l *layout) chartStroke(line *sheetplot.ChartStroke, color [3]uint8) {
	width := .35
	if line != nil {
		color = line.Color
		if line.Width > 0 {
			width = line.Width
		}
	}
	l.pdf.SetStrokeColor(color[0], color[1], color[2])
	l.pdf.SetLineWidth(width)
}

func (l *layout) sheetChart(chart sheetplot.Chart, frame chartRect, scale float64, labels chartLabelBounds) error {
	if frame.w < 75 || frame.h < 65 {
		return fmt.Errorf("%w: chart has insufficient printable space", sheetplot.ErrUnsupported)
	}
	if err := l.ctx.Err(); err != nil {
		return err
	}
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.clipChart(frame)
	l.pdf.SetFillColor(255, 255, 255)
	l.pdf.SetStrokeColor(165, 172, 180)
	l.pdf.SetLineWidth(.45)
	switch {
	case !chart.NoBorder && !chart.NoFill:
		l.pdf.RectFromUpperLeftWithStyle(frame.x, frame.y, frame.w, frame.h, "DF")
	case !chart.NoFill:
		l.pdf.RectFromUpperLeftWithStyle(frame.x, frame.y, frame.w, frame.h, "F")
	case !chart.NoBorder:
		l.pdf.RectFromUpperLeft(frame.x, frame.y, frame.w, frame.h)
	}
	if chart.PlotFill != nil && chart.LabelSize == 0 {
		chart.LabelSize = 9
	}
	if chart.LabelSize > 0 {
		chart.LabelSize = min(chart.LabelSize*scale, frame.h/8, frame.w/12)
	}

	area := chartRect{frame.x + 6, frame.y + 5, frame.w - 12, frame.h - 10}
	if chart.Title != "" {
		titleSize, err := l.chartTitle(chart, area, scale)
		if err != nil {
			return err
		}
		area.y, area.h = area.y+titleSize+5, area.h-titleSize-5
	}
	var legend chartRect
	var legendColumns int
	var err error
	if chart.Legend {
		legend, legendColumns, err = l.chartLegendFrame(chart, frame, &area, scale)
		if err != nil {
			return err
		}
	}
	switch {
	case chart.Circular():
		err = l.chartPie(chart, area)
	case chart.Kind == sheetplot.RadarChart:
		err = l.chartRadar(chart, area)
	default:
		err = l.chartCartesian(chart, area, labels)
	}
	if err != nil || !chart.Legend {
		return err
	}
	return l.chartLegend(chart, legend, legendColumns)
}

func (l *layout) chartTitle(chart sheetplot.Chart, area chartRect, scale float64) (float64, error) {
	font := chart.TitleFont
	if font.Size <= 0 {
		size := max(12, chart.LabelSize*1.1)
		return size, l.chartText(chart.Title, area.x, area.y, area.w, size, "center")
	}
	text := strings.Join(strings.Fields(chart.Title), " ")
	size := min(font.Size*scale, area.h/5, 48)
	face := officeTextFace(font.Family, font.Bold, font.Italic)
	// Measure with the actual faces, including CJK fallback runs.
	for attempt := 0; attempt < 2; attempt++ {
		var b wordRunBuilder
		if err := l.appendWordText(&b, text, size, face); err != nil {
			return 0, err
		}
		content := b.text(size)
		line, err := l.measureWordRunLine(content, officeLine{end: len(content.text)})
		if err != nil {
			return 0, err
		}
		if line.width <= area.w {
			l.pdf.SetTextColor(0, 0, 0)
			return size, l.drawWordRunLine(line, area.x, area.y, area.w, size+2, "center")
		}
		size = max(4, size*(area.w-.25)/line.width)
	}
	// Truncate unusually long captions at a readable size.
	return size, l.chartText(text, area.x, area.y, area.w, size, "center")
}

func (l *layout) chartText(text string, x, y, width, size float64, align string) error {
	if text == "" || width <= 0 {
		return nil
	}
	text = strings.Join(strings.Fields(text), " ")
	if err := l.setFont(size); err != nil {
		return err
	}
	w, err := l.pdf.MeasureTextWidth(text)
	if err != nil {
		return err
	}
	if w > width {
		size = max(4, size*(width-.25)/w)
	}
	lines, err := l.lines(text, size, width)
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		return nil
	}
	if len(lines) > 1 {
		text = strings.TrimSpace(lines[0]) + "…"
	} else {
		text = lines[0]
	}
	w, err = l.pdf.MeasureTextWidth(text)
	if err != nil {
		return err
	}
	l.pdf.SetTextColor(45, 57, 69)
	if align == "center" {
		x += max(0, (width-w)/2)
	} else if align == "right" {
		x += max(0, width-w)
	}
	return l.line(text, x, y, size+2)
}

const (
	chartCategoryFontSize   = 7
	chartCategoryLineHeight = chartCategoryFontSize + 2
)

type chartCategoryLabel struct {
	x, width float64
	size     float64
	offset   int
	lines    []string
}

// Each level occupies a separate row below the plot. Only adjacent
// categories with the same full parent path share a label. In particular,
// a slash in a cell value is literal and never denotes another level.
func (l *layout) chartCategoryRows(chart sheetplot.Chart, paths [][]string, plot chartRect) ([]chartCategoryLabel, float64, error) {
	if len(paths) == 0 || len(paths[0]) < 2 {
		return nil, 0, nil
	}
	depth := len(paths[0])
	for _, path := range paths {
		if len(path) != depth {
			return nil, 0, nil
		}
	}
	var labels []chartCategoryLabel
	rows := 0
	size := min(12, max(chartCategoryFontSize, chart.LabelSize))
	slot := plot.w / float64(len(paths))
	for level := depth - 1; level >= 0; level-- {
		height := 0
		for i := 0; i < len(paths); {
			j := i + 1
			for level < depth-1 && j < len(paths) && slices.Equal(paths[i][:level+1], paths[j][:level+1]) {
				j++
			}
			if text := strings.TrimSpace(paths[i][level]); text != "" {
				col := i
				if chart.XAxis.Reverse {
					col = len(paths) - j
				}
				width := float64(j-i)*slot - 2
				lines, err := l.lines(text, size, width)
				if err != nil {
					return nil, 0, err
				}
				height = max(height, len(lines))
				if float64(rows+height)*(size+2) > plot.h/3 {
					// Leave room for the plot and use flat labels instead.
					return nil, 0, nil
				}
				labels = append(labels, chartCategoryLabel{x: plot.x + float64(col)*slot + 1, width: width, size: size, offset: rows, lines: lines})
			}
			i = j
		}
		rows += height
	}
	return labels, float64(rows) * (size + 2), nil
}

func (l *layout) planChartCategoryLabels(chart sheetplot.Chart, categories []string, count int, plot, area chartRect) ([]chartCategoryLabel, float64, error) {
	skip := max(1, int(math.Ceil(float64(count)*22/plot.w)))
	if skip == 1 && !chart.CategoriesOnTicks && !chart.SingleLevelLabels && len(chart.Series) > 0 && len(chart.Series[0].CategoryLevels) == count {
		grouped, height, err := l.chartCategoryRows(chart, chart.Series[0].CategoryLevels, plot)
		if err != nil || height > 0 {
			return grouped, max(0, height-chartCategoryLineHeight), err
		}
	}
	intervals := count
	if chart.CategoriesOnTicks && count > 1 {
		intervals--
	}
	slotWidth := min(area.w, plot.w*float64(skip)/float64(intervals)) - 2
	maxLines := min(4, 1+int((plot.h-16)/chartCategoryLineHeight))
	lineCount := 1
	var labels []chartCategoryLabel
	for i := 0; i < count; i += skip {
		text := strconv.Itoa(i + 1)
		if i < len(categories) {
			text = categories[i]
		}
		// Keep explicit breaks and normalize spacing within each line.
		parts := strings.Split(text, "\n")
		for j := range parts {
			parts[j] = strings.Join(strings.Fields(parts[j]), " ")
		}
		center := plot.x + chartCategoryPosition(chart, i, count)*plot.w
		left := max(area.x, center-slotWidth/2)
		width := min(area.x+area.w, center+slotWidth/2) - left
		lines, err := l.lines(strings.Join(parts, "\n"), chartCategoryFontSize, width)
		if err != nil {
			return nil, 0, err
		}
		if len(lines) > maxLines {
			last := strings.TrimSpace(lines[maxLines-1])
			// Reserve room for the ellipsis on the final available line.
			dots, err := l.pdf.MeasureTextWidth("…")
			if err != nil {
				return nil, 0, err
			}
			end, _, err := l.officeLineEnd(last, width-dots, 0, nil)
			if err != nil {
				return nil, 0, err
			}
			lines = lines[:maxLines]
			lines[maxLines-1] = strings.TrimSpace(last[:end]) + "…"
		}
		labels = append(labels, chartCategoryLabel{x: left, width: width, size: chartCategoryFontSize, lines: lines})
		lineCount = max(lineCount, len(lines))
	}
	return labels, float64(lineCount-1) * chartCategoryLineHeight, nil
}

func (l *layout) drawChartCategoryLabels(labels []chartCategoryLabel, y float64) error {
	if len(labels) == 0 {
		return nil
	}
	if err := l.setFont(labels[0].size); err != nil {
		return err
	}
	l.pdf.SetTextColor(45, 57, 69)
	for _, label := range labels {
		lineHeight := label.size + 2
		for i, text := range label.lines {
			text = strings.TrimSpace(text)
			width, err := l.pdf.MeasureTextWidth(text)
			if err != nil {
				return err
			}
			x := label.x + max(0, (label.width-width)/2)
			if err := l.line(text, x, y+float64(label.offset+i)*lineHeight, lineHeight); err != nil {
				return err
			}
		}
	}
	return nil
}

func chartSeriesColor(series sheetplot.ChartSeries, index int) [3]uint8 {
	if series.HasColor {
		return series.Color
	}
	return sheetChartPalette[index%len(sheetChartPalette)]
}

func chartLineWidth(chart sheetplot.Chart, series sheetplot.ChartSeries) float64 {
	kind := chart.Kind
	if kind == sheetplot.ComboChart {
		kind = series.Kind
	}
	if series.NoLine || (kind != sheetplot.LineChart && kind != sheetplot.ScatterChart) {
		return 0
	}
	if series.LineWidth > 0 {
		return series.LineWidth
	}
	if kind == sheetplot.ScatterChart && !chart.LinkScatterPoints {
		return 0
	}
	return 1
}

func chartLegendEntry(chart sheetplot.Chart, i int) (string, [3]uint8) {
	if chart.Circular() {
		series := chart.Series[0]
		text := strconv.Itoa(i + 1)
		if i < len(series.Categories) {
			text = series.Categories[i]
		}
		return text, chartPointColor(series, i, sheetChartPalette[i%len(sheetChartPalette)])
	}
	return chart.Series[i].Name, chartSeriesColor(chart.Series[i], i)
}

func chartLegendKeyWidth(chart sheetplot.Chart, size float64) float64 {
	for _, s := range chart.Series {
		if chartLineWidth(chart, s) > 0 {
			return 2 * size
		}
	}
	return size * .65
}

func (l *layout) chartLegendFrame(chart sheetplot.Chart, frame chartRect, plot *chartRect, scale float64) (chartRect, int, error) {
	n := len(chart.Series)
	if chart.Circular() && n > 0 {
		n = len(chart.Series[0].Values)
	}
	if p := chart.LegendPosition; p != nil && n != 0 {
		x, y := frame.x+p.X*frame.w, frame.y+p.Y*frame.h
		w, h := frame.x+frame.w-x, frame.y+frame.h-y
		columns, rows := n, 1
		if p.Vertical {
			columns, rows = 1, n
		}
		if p.Width > 0 {
			w = min(w, max(p.Width*scale, 10*float64(columns)))
		}
		if p.Height > 0 {
			h = min(h, max(p.Height*scale, 11*float64(rows)))
		}
		if w >= 10*float64(columns) && h >= 11*float64(rows) {
			// Reserve room for a legend along the plot's right or bottom edge.
			if p.X >= 2.0/3 && p.Y < 2.0/3 && x-plot.x >= 75 {
				plot.w = min(plot.w, x-plot.x-3)
			} else if p.Y >= 2.0/3 && y-plot.y >= 40 {
				plot.h = min(plot.h, y-plot.y-2)
			}
			return chartRect{x, y, w, min(h, 13*float64(rows))}, columns, nil
		}
	}
	size := max(8, chart.LabelSize)
	if err := l.setFont(size); err != nil {
		return chartRect{}, 0, err
	}
	var widest float64
	for i := range n {
		text, _ := chartLegendEntry(chart, i)
		width, err := l.pdf.MeasureTextWidth(text)
		if err != nil {
			return chartRect{}, 0, err
		}
		widest = max(widest, width)
	}
	if (chart.LegendDock == "l" || chart.LegendDock == "r" || chart.LegendDock == "tr") && n > 0 && plot.w >= 132 && plot.h >= 11*float64(n) {
		w, h := min(plot.w*.32, max(36, widest+chartLegendKeyWidth(chart, size)+6)), min(plot.h, (size+5)*float64(n))
		legend := chartRect{plot.x + plot.w - w, plot.y + (plot.h-h)/2, w, h}
		if chart.LegendDock == "l" {
			legend.x = plot.x
			plot.x += w + 4
		} else if chart.LegendDock == "tr" {
			legend.y = plot.y
		}
		plot.w -= w + 4
		return legend, 1, nil
	}
	h := size + 7
	w := plot.w
	if n > 0 {
		w = min(w, (widest+chartLegendKeyWidth(chart, size)+12)*float64(n))
	}
	legend := chartRect{plot.x + (plot.w-w)/2, plot.y + plot.h - h, w, h}
	plot.h -= legend.h + 2
	if chart.LegendDock == "t" {
		legend.y = plot.y
		plot.y += legend.h + 2
	}
	return legend, n, nil
}

func (l *layout) chartLegend(chart sheetplot.Chart, rect chartRect, columns int) error {
	if columns == 0 {
		return nil
	}
	n := len(chart.Series)
	if chart.Circular() {
		n = len(chart.Series[0].Values)
	}
	if rect.w/float64(columns) < 10 {
		return fmt.Errorf("%w: too many chart legend entries for the print area", sheetplot.ErrUnsupported)
	}
	columnWidth := rect.w / float64(columns)
	rowHeight := rect.h / float64((n+columns-1)/columns)
	size := min(rowHeight-2, max(8, chart.LabelSize))
	keyWidth := min(chartLegendKeyWidth(chart, size), columnWidth*.45)
	for i := 0; i < n; i++ {
		x := rect.x + float64(i%columns)*columnWidth
		y := rect.y + float64(i/columns)*rowHeight
		entry := i
		if columns == 1 && chart.Stacked && (chart.Kind == sheetplot.AreaChart || chart.Kind == sheetplot.LineChart) && !chart.YAxis.Reverse {
			// Read down the vertical stack from its uppermost band.
			entry = n - 1 - i
		}
		text, color := chartLegendEntry(chart, entry)
		l.pdf.SetFillColor(color[0], color[1], color[2])
		center := gopdf.Point{X: x + keyWidth/2, Y: y + rowHeight/2}
		var stroke float64
		var marker *sheetplot.ChartMarker
		if !chart.Circular() {
			s := chart.Series[entry]
			stroke = chartLineWidth(chart, s)
			marker = s.Marker
		}
		if stroke > 0 {
			l.pdf.SetStrokeColor(color[0], color[1], color[2])
			l.pdf.SetLineWidth(stroke)
			l.pdf.Line(x, center.Y, x+keyWidth, center.Y)
		}
		switch {
		case chart.Kind == sheetplot.BubbleChart:
			drawSlideEllipse(&l.pdf, center.X-2.5, center.Y-2.5, 5, 5, "F")
		case marker != nil && marker.Shape != sheetplot.MarkerNone:
			m := *marker
			m.Size = min(m.Size, 5)
			l.drawChartMarker(center, m)
		case stroke == 0:
			side := min(size*.65, keyWidth)
			l.pdf.RectFromUpperLeftWithStyle(center.X-side/2, center.Y-side/2, side, side, "F")
		}
		if err := l.chartText(text, x+keyWidth+2, y+1, columnWidth-keyWidth-4, size, ""); err != nil {
			return err
		}
	}
	return nil
}

func (l *layout) chartPie(chart sheetplot.Chart, area chartRect) error {
	if chart.Kind == sheetplot.PieChart && len(chart.Series) != 1 || area.h < 20 {
		return fmt.Errorf("%w: unsupported circular chart layout", sheetplot.ErrUnsupported)
	}
	radius := min(area.w, area.h)/2 - 3
	center := gopdf.Point{X: area.x + area.w/2, Y: area.y + area.h/2}
	hole := radius * chart.HolePercent / 100
	ringWidth := (radius - hole) / float64(len(chart.Series))
	for ring, series := range chart.Series {
		inner := hole + float64(ring)*ringWidth
		outer := inner + ringWidth
		var total float64
		for _, value := range series.Values {
			if value.Valid {
				total += math.Abs(value.Number)
			}
		}
		if total == 0 {
			continue
		}
		start := (math.Mod(chart.FirstSlice, 360) - 90) * math.Pi / 180
		for i, value := range series.Values {
			if !value.Valid || value.Number == 0 {
				continue
			}
			angle := 2 * math.Pi * (math.Abs(value.Number) / total)
			color := chartPointColor(series, i, sheetChartPalette[i%len(sheetChartPalette)])
			l.pdf.SetFillColor(color[0], color[1], color[2])
			l.pdf.Polygon(circularSector(center, inner, outer, start, angle), "F")
			start += angle
		}
	}
	return nil
}

func circularSector(center gopdf.Point, inner, outer, start, sweep float64) []gopdf.Point {
	segments := max(2, int(math.Ceil(sweep*24)))
	path := make([]gopdf.Point, 0, segments*2+3)
	point := func(radius float64, step int) gopdf.Point {
		angle := start + sweep*float64(step)/float64(segments)
		return gopdf.Point{X: center.X + radius*math.Cos(angle), Y: center.Y + radius*math.Sin(angle)}
	}
	for i := 0; i <= segments; i++ {
		path = append(path, point(outer, i))
	}
	if inner == 0 {
		path = append(path, center)
	} else {
		for i := segments; i >= 0; i-- {
			path = append(path, point(inner, i))
		}
	}
	return append(path, path[0])
}

type chartScale struct {
	min, max, step float64
	reverse        bool
	logBase        float64
}

const maxChartMajorTicks = 512

func makeChartScale(axis sheetplot.ChartAxis, minValue, maxValue float64, autoIntervals int) (chartScale, error) {
	if axis.LogBase != 0 {
		return makeLogChartScale(axis, minValue, maxValue, autoIntervals)
	}
	if !(minValue < maxValue) {
		span := max(1, math.Abs(minValue)*.1)
		minValue, maxValue = minValue-span, maxValue+span
	}
	if axis.FixedMin {
		minValue = axis.Min
	}
	if axis.FixedMax {
		maxValue = axis.Max
	}
	if !(minValue < maxValue) {
		return chartScale{}, fmt.Errorf("%w: empty numeric chart axis", sheetplot.ErrUnsupported)
	}
	step := axis.MajorUnit
	if step == 0 {
		delta := (maxValue - minValue) / float64(autoIntervals)
		base := math.Pow(10, math.Floor(math.Log10(delta)))
		for _, factor := range []float64{1, 2, 2.5, 5, 10} {
			step = base * factor
			if step >= delta {
				break
			}
		}
	}
	if !(step > 0) || math.IsInf(step, 0) {
		return chartScale{}, fmt.Errorf("%w: invalid numeric chart axis", sheetplot.ErrUnsupported)
	}
	if !axis.FixedMin {
		minValue = math.Floor(minValue/step) * step
	}
	if !axis.FixedMax {
		maxValue = math.Ceil(maxValue/step) * step
	}
	ticks := (maxValue - minValue) / step
	if !(ticks >= 0 && ticks < maxChartMajorTicks) || minValue+step == minValue {
		return chartScale{}, fmt.Errorf("%w: chart major unit produces too many ticks", sheetplot.ErrUnsupported)
	}
	return chartScale{min: minValue, max: maxValue, step: step, reverse: axis.Reverse}, nil
}

func scatterChartScale(axis sheetplot.ChartAxis, low, high float64, expandToZero bool) (chartScale, error) {
	if axis.LogBase != 0 {
		return makeLogChartScale(axis, low, high, 8)
	}
	// Leave space around the outer markers. Keep zero as the natural
	// baseline for a Y series with a broad one-sided range.
	switch {
	case expandToZero && low > 0 && low <= high*5/6:
		low = 0
	case expandToZero && high < 0 && high >= low*5/6:
		high = 0
	}
	padding := (high - low) / 20
	if low < 0 {
		low -= padding
	} else {
		low = max(0, low-padding)
	}
	if high < 0 {
		high = min(0, high+padding)
	} else if high != 0 {
		high += padding
	}
	return makeChartScale(axis, low, high, 8)
}

func (s chartScale) unit(value float64) float64 {
	if s.logBase != 0 {
		value = math.Log10(value) / math.Log10(s.logBase)
	}
	normalized := (value - s.min) / (s.max - s.min)
	if s.reverse {
		return 1 - normalized
	}
	return normalized
}

func (s chartScale) ticks() []float64 {
	if s.logBase != 0 {
		return s.logTicks()
	}
	var ticks []float64
	for i := range maxChartMajorTicks {
		v := s.min + float64(i)*s.step
		if v > s.max+s.step*.00001 {
			break
		}
		ticks = append(ticks, v)
	}
	return ticks
}

func chartTickLabel(value float64) string {
	if value == math.Trunc(value) && math.Abs(value) < 1e11 {
		return strconv.FormatFloat(value, 'f', 0, 64)
	}
	return strconv.FormatFloat(value, 'g', 5, 64)
}

type plotSeries struct {
	series       sheetplot.ChartSeries
	starts, ends []float64
}

func chartPlotValues(chart sheetplot.Chart, count int) ([]plotSeries, float64, float64) {
	plots := make([]plotSeries, len(chart.Series))
	positive, negative := make([]float64, count), make([]float64, count)
	totalsPositive, totalsNegative := make([]float64, count), make([]float64, count)
	stackedTrace := chart.Stacked && (chart.Kind == sheetplot.LineChart || chart.Kind == sheetplot.AreaChart)
	for i, series := range chart.Series {
		if stackedTrace {
			series.Values = stackedChartValues(series.Values, count, chart.EmptyCells)
		}
		plots[i] = plotSeries{series: series, starts: make([]float64, len(series.Values)), ends: make([]float64, len(series.Values))}
	}
	if chart.Percent {
		for _, plot := range plots {
			for i, value := range plot.series.Values {
				if !value.Valid {
					continue
				}
				if stackedTrace {
					totalsPositive[i] += math.Abs(value.Number)
				} else {
					totalsPositive[i] += max(0, value.Number)
					totalsNegative[i] += min(0, value.Number)
				}
			}
		}
	}
	minY, maxY := math.Inf(1), math.Inf(-1)
	if chart.YAxis.LogBase == 0 && (chart.Kind == sheetplot.ColumnChart || chart.Kind == sheetplot.BarChart || chart.Kind == sheetplot.AreaChart) {
		minY, maxY = 0, 0
	}
	if stackedTrace && chart.Percent && chart.YAxis.LogBase == 0 {
		minY, maxY = 0, 1
	}
	for i, plot := range plots {
		series := plot.series
		if chart.YAxis.LogBase == 0 && (series.Kind == sheetplot.ColumnChart || series.Kind == sheetplot.AreaChart) {
			minY, maxY = min(minY, 0), max(maxY, 0)
		}
		for j, value := range series.Values {
			if !value.Valid || !chart.YAxis.Accepts(value.Number) ||
				chart.XY() && chart.XAxis.LogBase != 0 && (j >= len(series.X) || !series.X[j].Valid || !chart.XAxis.Accepts(series.X[j].Number)) {
				continue
			}
			v := value.Number
			if chart.Percent {
				if stackedTrace {
					if total := totalsPositive[j]; total != 0 {
						v = math.Abs(v) / total
					}
				} else if v > 0 {
					v /= totalsPositive[j]
				} else if v < 0 {
					v /= -totalsNegative[j]
				}
			}
			var start float64
			if chart.Stacked || chart.Percent {
				if v < 0 && !stackedTrace {
					start = negative[j]
					negative[j] += v
				} else {
					start = positive[j]
					positive[j] += v
				}
			}
			end := start + v
			if stackedTrace && chart.Percent {
				start, end = min(start, 1), min(end, 1)
			}
			plots[i].starts[j], plots[i].ends[j] = start, end
			minY, maxY = min(minY, end), max(maxY, end)
		}
	}
	if math.IsInf(minY, 0) {
		minY, maxY = 0, 1
	}
	return plots, minY, maxY
}

// Each pane owns an entire tick label by its center. Recenter labels
// close to an edge so that a multi-digit number never straddles pages.
func (l *layout) chartHorizontalTick(text string, center, y, size float64, bounds chartLabelBounds) error {
	if center < bounds.left || center >= bounds.right {
		return nil
	}
	width := min(30, bounds.right-bounds.left)
	if err := l.setFont(size); err != nil {
		return err
	}
	advance, err := l.pdf.MeasureTextWidth(text)
	if err != nil {
		return err
	}
	width = min(width, advance+.5)
	x := max(bounds.left, min(center-width/2, bounds.right-width))
	return l.chartText(text, x, y, width, size, "center")
}

func (l *layout) chartCartesian(chart sheetplot.Chart, area chartRect, labels chartLabelBounds) error {
	var count int
	var categories []string
	for _, series := range chart.Series {
		count = max(count, len(series.Values))
		if len(categories) == 0 {
			categories = series.Categories
		}
	}
	if count == 0 {
		return nil
	}
	plots, minY, maxY := chartPlotValues(chart, count)
	scatter := chart.XY()
	bubbles := chart.Kind == sheetplot.BubbleChart
	var maxBubble float64
	var bubbleBounds bubbleExtent
	if bubbles {
		bubbleBounds, maxBubble = chartBubbleBounds(chart)
	}
	var scaleY chartScale
	var err error
	switch {
	case bubbles && maxBubble > 0:
		scaleY, err = bubbleBounds.axis(chart.YAxis, chart.Bubbles.Scale, false)
	case scatter:
		scaleY, err = scatterChartScale(chart.YAxis, minY, maxY, true)
	case (chart.Kind == sheetplot.ColumnChart || chart.Kind == sheetplot.BarChart || chart.Kind == sheetplot.LineChart) && (!chart.Stacked || len(chart.Series) == 1 && !chart.Percent):
		if chart.Kind == sheetplot.LineChart && chart.YAxis.LogBase == 0 && minY > 0 && minY <= maxY*5/6 {
			minY = 0
		}
		// Leave room for the tops of columns and line markers on automatic axes.
		if maxY > 0 && !chart.YAxis.FixedMax && chart.YAxis.LogBase == 0 {
			maxY += (maxY - minY) * .05
		}
		scaleY, err = makeChartScale(chart.YAxis, minY, maxY, 10)
	default:
		scaleY, err = makeChartScale(chart.YAxis, minY, maxY, 5)
	}
	if err != nil {
		return err
	}
	horizontal := chart.Kind == sheetplot.BarChart
	scaleX := chartScale{max: float64(count), step: 1}
	dates := makeChartDateScale(chart)
	switch {
	case bubbles && maxBubble > 0:
		scaleX, err = bubbleBounds.axis(chart.XAxis, chart.Bubbles.Scale, true)
	case bubbles:
		scaleX, err = scatterChartScale(chart.XAxis, 0, 1, false)
	case scatter:
		minX, maxX := math.Inf(1), math.Inf(-1)
		for _, series := range chart.Series {
			for i, point := range series.X {
				yVisible := chart.YAxis.LogBase == 0 || i < len(series.Values) && series.Values[i].Valid && chart.YAxis.Accepts(series.Values[i].Number)
				if point.Valid && chart.XAxis.Accepts(point.Number) && yVisible {
					minX, maxX = min(minX, point.Number), max(maxX, point.Number)
				}
			}
		}
		if math.IsInf(minX, 0) {
			minX, maxX = 0, 1
		}
		scaleX, err = scatterChartScale(chart.XAxis, minX, maxX, false)
	}
	if err != nil {
		return err
	}
	if chart.YTitle != "" {
		if err := l.chartText(chart.YTitle, area.x, area.y, area.w, 8, ""); err != nil {
			return err
		}
		area.y, area.h = area.y+12, area.h-12
	}
	if chart.XTitle != "" {
		if err := l.chartText(chart.XTitle, area.x, area.y+area.h-10, area.w, 8, "center"); err != nil {
			return err
		}
		area.h -= 12
	}
	labelSize := max(7, chart.LabelSize)
	labelWidth := min(max(42, labelSize*3.7), area.w*.26)
	var datePlan chartDatePlan
	if dates != nil && horizontal {
		datePlan, err = l.planChartDateTicks(dates, area.h-15, 0, true)
		if err != nil {
			return err
		}
		// Leave space for full date labels to the left of horizontal bars.
		labelWidth = max(labelWidth, min(datePlan.widest+3, area.w-24))
	}
	padding := max(0, labelSize-7)
	rightPadding := padding
	if scatter {
		// Numeric ticks are fitted within their pane by chartHorizontalTick.
		// Growing a font must not shift the last point into another pane.
		rightPadding = 0
	}
	plot := chartRect{area.x + labelWidth, area.y + 2 + padding, area.w - labelWidth - 3 - rightPadding, area.h - 15 - 2*padding}
	if plot.w < 20 || plot.h < 16 {
		return fmt.Errorf("%w: chart plot area is too small", sheetplot.ErrUnsupported)
	}
	var categoryLabels []chartCategoryLabel
	if dates != nil && !horizontal {
		datePlan, err = l.planChartDateTicks(dates, plot.w, plot.h, false)
		if err != nil {
			return err
		}
		plot.h -= datePlan.tiltHeight
	} else if !scatter && !horizontal {
		var extraHeight float64
		categoryLabels, extraHeight, err = l.planChartCategoryLabels(chart, categories, count, plot, area)
		if err != nil {
			return err
		}
		plot.h -= extraHeight
	}
	gridColor := [3]uint8{199, 205, 211}
	if fill := chart.PlotFill; fill != nil {
		l.pdf.SetFillColor(fill[0], fill[1], fill[2])
		l.pdf.RectFromUpperLeftWithStyle(plot.x, plot.y, plot.w, plot.h, "F")
		gridColor = [3]uint8{80, 80, 80}
	}
	l.chartStroke(chart.YAxis.Grid, gridColor)
	for _, tick := range scaleY.ticks() {
		number := chartNumber(tick, chart.YAxis.NumberFormat)
		if chart.Percent {
			number = chartTickLabel(tick*100) + "%"
		}
		if horizontal {
			x := plot.x + scaleY.unit(tick)*plot.w
			if !chart.YAxis.HideGridlines {
				l.pdf.Line(x, plot.y, x, plot.y+plot.h)
			}
			if err := l.chartHorizontalTick(number, x, plot.y+plot.h+2, labelSize, labels); err != nil {
				return err
			}
		} else {
			y := plot.y + (1-scaleY.unit(tick))*plot.h
			if !chart.YAxis.HideGridlines {
				l.pdf.Line(plot.x, y, plot.x+plot.w, y)
			}
			if err := l.chartText(number, area.x, y-(labelSize+1)/2, labelWidth-3, labelSize, "right"); err != nil {
				return err
			}
		}
	}
	if scatter {
		l.chartStroke(chart.XAxis.Grid, gridColor)
		for _, tick := range scaleX.ticks() {
			x := plot.x + scaleX.unit(tick)*plot.w
			if !chart.XAxis.HideGridlines {
				l.pdf.Line(x, plot.y, x, plot.y+plot.h)
			}
			if err := l.chartHorizontalTick(chartNumber(tick, chart.XAxis.NumberFormat), x, plot.y+plot.h+2, labelSize, labels); err != nil {
				return err
			}
		}
	} else if dates != nil {
		if err := l.drawChartDateTicks(dates, datePlan, plot, area, labelWidth, horizontal, labels); err != nil {
			return err
		}
	} else if horizontal {
		skip := max(1, int(math.Ceil(float64(count)*22/plot.h)))
		for i := 0; i < count; i += skip {
			label := strconv.Itoa(i + 1)
			if i < len(categories) {
				label = categories[i]
			}
			y := plot.y + chartCategoryPosition(chart, i, count)*plot.h
			if err := l.chartText(label, area.x, y-(labelSize+1)/2, labelWidth-3, labelSize, "right"); err != nil {
				return err
			}
		}
	} else if err := l.drawChartCategoryLabels(categoryLabels, plot.y+plot.h+2); err != nil {
		return err
	}
	axisColor := [3]uint8{95, 104, 113}
	if chart.NoPlotBorder || chart.PlotFill == nil && (chart.BarGap != nil || chart.YAxis.HideGridlines || scatter) {
		left, bottom := chart.YAxis, chart.XAxis
		if horizontal {
			left, bottom = bottom, left
		}
		if !left.HideLine {
			l.chartStroke(left.Line, axisColor)
			l.pdf.Line(plot.x, plot.y, plot.x, plot.y+plot.h)
		}
		if !bottom.HideLine {
			l.chartStroke(bottom.Line, axisColor)
			l.pdf.Line(plot.x, plot.y+plot.h, plot.x+plot.w, plot.y+plot.h)
		}
	} else {
		l.chartStroke(nil, axisColor)
		l.pdf.RectFromUpperLeft(plot.x, plot.y, plot.w, plot.h)
	}
	if bubbles {
		l.pdf.SaveGraphicsState()
		defer l.pdf.RestoreGraphicsState()
		l.clipChart(plot)
		return l.drawChartBubbles(chart, plot, scaleX, scaleY, maxBubble)
	}
	barCount := 0
	for _, series := range plots {
		kind := chart.Kind
		if chart.Kind == sheetplot.ComboChart {
			kind = series.series.Kind
		}
		if kind == sheetplot.BarChart || kind == sheetplot.ColumnChart {
			barCount++
		}
	}
	barIndex := 0
	for i, series := range plots {
		color := chartSeriesColor(series.series, i)
		l.pdf.SetStrokeColor(color[0], color[1], color[2])
		l.pdf.SetFillColor(color[0], color[1], color[2])
		group := chart
		if chart.Kind == sheetplot.ComboChart {
			group.Kind = series.series.Kind
		}
		if group.Kind == sheetplot.BarChart || group.Kind == sheetplot.ColumnChart {
			if err := l.chartBars(group, plot, scaleY, dates, series, count, barIndex, barCount, color); err != nil {
				return err
			}
			barIndex++
		} else {
			l.chartLine(group, plot, scaleX, scaleY, dates, series, count)
		}
	}

	return nil
}

func (l *layout) chartBars(chart sheetplot.Chart, plot chartRect, axis chartScale, dates *chartDateScale, series plotSeries, count, index, countSeries int, baseColor [3]uint8) error {
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.clipChart(plot)
	horizontal := chart.Kind == sheetplot.BarChart
	length := plot.w
	if horizontal {
		length = plot.h
	}
	thickness := length / float64(count)
	if dates != nil {
		thickness = min(length, length/(dates.max-dates.min))
	}
	band := thickness * .72
	if chart.BarGap != nil {
		bars := float64(countSeries)
		if chart.Stacked || chart.Percent {
			bars = 1
		}
		band = thickness * bars / (bars + *chart.BarGap/100)
	}
	size, offset := band, (thickness-band)/2
	if !chart.Stacked && !chart.Percent {
		size = band / float64(countSeries)
		offset += float64(index) * size
	}
	for i, v := range series.series.Values {
		if !v.Valid || !chart.YAxis.Accepts(series.ends[i]) {
			continue
		}
		from, to := axis.baseline(), axis.unit(series.ends[i])
		if chart.YAxis.Accepts(series.starts[i]) {
			from = axis.unit(series.starts[i])
		}
		low, span := min(from, to), math.Abs(to-from)
		position := chartCategoryPosition(chart, i, count)*length - thickness/2 + offset
		if dates != nil {
			date, ok := chartDateValue(series.series, i)
			if !ok {
				continue
			}
			position = dates.pointPosition(date)*length - thickness/2 + offset
		}
		color := chartPointColor(series.series, i, baseColor)
		l.pdf.SetFillColor(color[0], color[1], color[2])
		if horizontal {
			l.pdf.RectFromUpperLeftWithStyle(plot.x+low*plot.w, plot.y+position, span*plot.w, size, "F")
		} else {
			mode := "F"
			if chart.PlotFill != nil {
				mode = "DF"
				l.pdf.SetStrokeColor(0, 0, 0)
				l.pdf.SetLineWidth(.65)
			}
			l.pdf.RectFromUpperLeftWithStyle(plot.x+position, plot.y+(1-low-span)*plot.h, size, span*plot.h, mode)
		}
		if series.series.ShowValue {
			value := chartNumber(v.Number, series.series.ValueFormat)
			if err := l.chartBarValue(value, series.series.ValuePosition, plot, horizontal, from, to, position, size, max(7, chart.LabelSize)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *layout) chartLine(chart sheetplot.Chart, plot chartRect, axisX, axisY chartScale, dates *chartDateScale, series plotSeries, count int) {
	// Clip connecting segments and filled areas to the plot. Markers are
	// clipped to the chart frame only, provided their centers are in range.
	l.pdf.SaveGraphicsState()
	l.clipChart(plot)
	var markers []gopdf.Point
	kind := chart.Kind
	stroke := chartLineWidth(chart, series.series)
	if stroke > 0 {
		l.pdf.SetLineWidth(stroke)
	}
	var run []gopdf.Point
	var bases []gopdf.Point
	flush := func() {
		if kind == sheetplot.AreaChart && len(run) > 1 {
			if chart.Stacked {
				for i := len(bases) - 1; i >= 0; i-- {
					run = append(run, bases[i])
				}
				l.pdf.Polygon(append(run, run[0]), "F")
			} else {
				base := plot.y + (1-axisY.baseline())*plot.h
				shape := append(run, gopdf.Point{X: run[len(run)-1].X, Y: base}, gopdf.Point{X: run[0].X, Y: base}, run[0])
				l.pdf.Polygon(shape, "F")
			}
		}
		run = run[:0]
		bases = bases[:0]
	}
	for i, value := range series.series.Values {
		if !value.Valid || !chart.YAxis.Accepts(series.ends[i]) {
			if chart.EmptyCells != "span" {
				flush()
			}
			continue
		}
		x := chartCategoryPosition(chart, i, count)
		if dates != nil {
			date, ok := chartDateValue(series.series, i)
			if !ok {
				if chart.EmptyCells != "span" {
					flush()
				}
				continue
			}
			x = dates.pointPosition(date)
		} else if kind == sheetplot.ScatterChart {
			if i >= len(series.series.X) || !series.series.X[i].Valid || !chart.XAxis.Accepts(series.series.X[i].Number) {
				if chart.EmptyCells != "span" {
					flush()
				}
				continue
			}
			x = axisX.unit(series.series.X[i].Number)
		}
		y := 1 - axisY.unit(series.ends[i])
		point := gopdf.Point{X: plot.x + x*plot.w, Y: plot.y + y*plot.h}
		if stroke > 0 && len(run) != 0 {
			last := run[len(run)-1]
			l.pdf.Line(last.X, last.Y, point.X, point.Y)
		}
		if kind == sheetplot.LineChart || kind == sheetplot.ScatterChart {
			// Allow rounding at the exact end of a logarithmic axis.
			const epsilon = 1e-10
			if x >= -epsilon && x <= 1+epsilon && y >= -epsilon && y <= 1+epsilon {
				markers = append(markers, point)
			}
			if stroke == 0 {
				continue
			}
		}
		run = append(run, point)
		if kind == sheetplot.AreaChart && chart.Stacked {
			base := axisY.baseline()
			if chart.YAxis.Accepts(series.starts[i]) {
				base = axisY.unit(series.starts[i])
			}
			bases = append(bases, gopdf.Point{X: point.X, Y: plot.y + (1-base)*plot.h})
		}
	}
	flush()
	l.pdf.RestoreGraphicsState()
	for _, point := range markers {
		switch {
		case series.series.Marker != nil:
			l.drawChartMarker(point, *series.series.Marker)
		case kind == sheetplot.LineChart:
			l.pdf.RectFromUpperLeftWithStyle(point.X-1, point.Y-1, 2, 2, "F")
		case !chart.HideScatterMarkers:
			l.pdf.RectFromUpperLeftWithStyle(point.X-2, point.Y-2, 4, 4, "F")
		}
	}
}

func chartCategoryPosition(chart sheetplot.Chart, index, count int) float64 {
	position := (float64(index) + .5) / float64(count)
	if chart.CategoriesOnTicks && count > 1 {
		position = float64(index) / float64(count-1)
	}
	// Bar categories run from bottom to top unless the category axis is reversed.
	if chart.XAxis.Reverse != (chart.Kind == sheetplot.BarChart) {
		return 1 - position
	}
	return position
}
