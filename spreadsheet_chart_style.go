package docconvert

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/legacyxls/biff"
	"github.com/hanxi/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
)

// Both DrawingML chart hosts use the same scheme colors and transformations.
func workbookChartTheme(book *excelize.File) pptTableThemeContext {
	var theme pptTableThemeContext
	if book == nil || book.Theme == nil {
		return theme
	}
	for i, name := range []string{"lt1", "dk1", "lt2", "dk2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6"} {
		rgb := book.GetBaseColor("", 0, &i)
		theme.Theme.Elements.Colors.Entries = append(theme.Theme.Elements.Colors.Entries, pptNamedPaint{
			XMLName: xml.Name{Local: name}, pptPaint: pptPaint{RGB: &pptColorValue{Value: rgb}},
		})
	}
	return theme
}

func (f chartXMLFont) points() float64 {
	if f.Size < 100 || f.Size > 400000 {
		return 0
	}
	return min(32, float64(f.Size)/100)
}

func (text chartXMLText) titleFont() sheetplot.ChartFont {
	if text.Rich == nil || len(text.Rich.Paragraphs) == 0 {
		return sheetplot.ChartFont{}
	}
	// Use the paragraph defaults and first visible run for the one-line title.
	style := sheetplot.ChartFont{Family: "Arial", Size: 18, Bold: true}
	apply := func(f chartXMLFont) {
		if size := f.points(); size > 0 {
			style.Size = size
		}
		if f.Bold != nil {
			style.Bold = *f.Bold
		}
		if f.Italic != nil {
			style.Italic = *f.Italic
		}
		if family := f.Latin.Name; family != "" && !strings.HasPrefix(family, "+") {
			style.Family = family
		}
	}
	p := text.Rich.Paragraphs[0]
	apply(p.Default)
	for _, run := range p.Parts {
		if strings.TrimSpace(run.Text) != "" {
			apply(run.Font)
			break
		}
	}
	return style
}

func applyChartStyle(series *sheetplot.ChartSeries, theme pptTableThemeContext, src chartXMLSeries, group chartXMLGroup, chart sheetplot.Chart, idx int) {
	accent := func(i int) pptTableRGB {
		return theme.rgb(pptPaint{Scheme: &pptColorValue{Value: "accent" + strconv.Itoa(i%6+1)}}, pptTableRGB{})
	}
	color := theme.rgb(src.Style.Fill, pptTableRGB{})
	if series.Kind == sheetplot.LineChart || series.Kind == sheetplot.ScatterChart {
		series.NoLine = src.Style.Line.None != nil
		if w := src.Style.Line.Width; w > 0 {
			series.LineWidth = min(32, float64(w)/emuPerPoint)
		}
		if line := theme.rgb(src.Style.Line.Fill, pptTableRGB{}); line.ok {
			color = line
		}
	}
	if !color.ok {
		color = accent(idx)
	}
	if color.ok {
		series.HasColor, series.Color = true, [3]uint8{color.r, color.g, color.b}
		series.FillTransparency = color.transparency
	}
	setPoint := func(i int, c pptTableRGB) {
		if i < 0 || i >= len(series.Values) || !c.ok {
			return
		}
		if series.PointColors == nil {
			series.PointColors = make(map[int][3]uint8)
		}
		series.PointColors[i] = [3]uint8{c.r, c.g, c.b}
	}
	if chart.Circular() || group.VaryColors != nil && group.VaryColors.Value == "1" && len(group.Series) == 1 {
		for i := range series.Values {
			setPoint(i, accent(i))
		}
	}
	for _, pt := range src.Points {
		if pt.Index != nil {
			setPoint(pt.Index.Value, theme.rgb(pt.Fill, pptTableRGB{}))
		}
	}
	for _, labels := range []chartXMLLabels{group.Labels, src.Labels} {
		if labels.Show != nil {
			series.ShowValue = labels.Show.Value != "0" && labels.Show.Value != "false"
		}
		if labels.Position.Value != "" {
			series.ValuePosition = labels.Position.Value
		}
		if labels.Format.Code != "" {
			series.ValueFormat = labels.Format.Code
		}
	}
	if series.ValueFormat == "" {
		series.ValueFormat = chart.YAxis.NumberFormat
		if (series.ValueFormat == "" || strings.EqualFold(series.ValueFormat, "General")) && src.Val.Numbers != nil && src.Val.Numbers.Numbers != nil {
			series.ValueFormat = src.Val.Numbers.Numbers.Format
		}
	}
}

func chartNumber(v float64, format string) string {
	if format != "" && len(format) <= 255 && !strings.EqualFold(format, "General") {
		return biff.FormatNumber(v, format, false)
	}
	return chartTickLabel(v)
}

func chartPointColor(series sheetplot.ChartSeries, index int, fallback [3]uint8) [3]uint8 {
	if color, ok := series.PointColors[index]; ok {
		return color
	}
	return fallback
}

// Keep outside labels inside the plot clip at the end of an automatic scale.
func (l *layout) chartBarValue(value, placement string, plot chartRect, horizontal bool, from, to, position, thickness, size float64) error {
	if to < 0 || to > 1 || thickness < 4 {
		return nil
	}
	if horizontal {
		size = min(size, thickness-1)
		if err := l.setFont(size); err != nil {
			return err
		}
		w, err := l.pdf.MeasureTextWidth(value)
		if err != nil {
			return err
		}
		w = min(plot.w, w+2)
		x := to*plot.w + 1
		if to < from {
			x -= w + 2
		}
		switch placement {
		case "ctr":
			x = ((from+to)*plot.w - w) / 2
		case "inBase":
			x = from*plot.w + 1
			if to < from {
				x -= w + 2
			}
		case "inEnd":
			x = to*plot.w - w - 1
			if to < from {
				x += w + 2
			}
		}
		return l.chartText(value, plot.x+min(max(0, x), plot.w-w), plot.y+position+(thickness-size-2)/2, w, size, "center")
	}
	y := (1-to)*plot.h - size - 3
	if to < from {
		y += size + 4
	}
	switch placement {
	case "ctr":
		y = (1-(from+to)/2)*plot.h - size/2 - 1
	case "inBase":
		y = (1-from)*plot.h - size - 3
		if to < from {
			y += size + 4
		}
	case "inEnd":
		y = (1-to)*plot.h + 1
		if to < from {
			y -= size + 4
		}
	}
	return l.chartText(value, plot.x+position, plot.y+min(max(0, y), plot.h-size-2), thickness, size, "center")
}
