package docconvert

import (
	"math"

	"github.com/hanxi/docconvert/internal/sheetplot"
)

type bubbleExtent struct{ visible, all chartRect }

func chartBubbleBounds(chart sheetplot.Chart) (bubbleExtent, float64) {
	left, right, bottom, top := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	x0, x1, y0, y1 := left, right, bottom, top
	largest := 0.0
	for _, series := range chart.Series {
		for i := range min(len(series.X), len(series.Values), len(series.BubbleSizes)) {
			x, y, size := series.X[i], series.Values[i], series.BubbleSizes[i]
			if !x.Valid || !y.Valid || !chart.XAxis.Accepts(x.Number) || !chart.YAxis.Accepts(y.Number) ||
				!size.Valid || size.Number == 0 {
				continue
			}
			// A hidden negative size still supplies an X/Y coordinate.
			x0, x1 = min(x0, x.Number), max(x1, x.Number)
			y0, y1 = min(y0, y.Number), max(y1, y.Number)
			if size.Number < 0 && !chart.Bubbles.ShowNegative {
				continue
			}
			left, right = min(left, x.Number), max(right, x.Number)
			bottom, top = min(bottom, y.Number), max(top, y.Number)
			largest = max(largest, math.Abs(size.Number))
		}
	}
	if largest == 0 {
		return bubbleExtent{}, 0
	}
	return bubbleExtent{visible: chartRect{x: left, y: bottom, w: right - left, h: top - bottom}, all: chartRect{x: x0, y: y0, w: x1 - x0, h: y1 - y0}}, largest
}

// The default maximum diameter is a quarter of the shorter plot side.
const defaultBubbleDiameter = .25

func (e bubbleExtent) axis(axis sheetplot.ChartAxis, scale float64, horizontal bool) (chartScale, error) {
	low, high, outerLow, outerHigh := e.visible.y, e.visible.y+e.visible.h, e.all.y, e.all.y+e.all.h
	if horizontal {
		low, high, outerLow, outerHigh = e.visible.x, e.visible.x+e.visible.w, e.all.x, e.all.x+e.all.w
	}
	if axis.LogBase != 0 {
		return makeLogChartScale(axis, outerLow, outerHigh, 8)
	}
	// Expand automatic bounds so that the largest circle can fit even when
	// its centre is at an extreme. Saved limits still specify the clip.
	radiusFraction := defaultBubbleDiameter * (scale / 100) / 2
	padding := (high - low) * radiusFraction / (1 - 2*radiusFraction)
	minValue, maxValue := min(low-padding, outerLow), max(high+padding, outerHigh)
	if outerLow >= 0 && outerLow <= outerHigh/2 {
		minValue = 0
	}
	if outerHigh <= 0 && outerHigh >= outerLow/2 {
		maxValue = 0
	}
	if outerHigh > high {
		maxValue = max(maxValue, outerHigh+(outerHigh-outerLow)*.05)
	}
	if outerLow < low {
		minValue = min(minValue, outerLow-(outerHigh-outerLow)*.05)
	}
	return makeChartScale(axis, minValue, maxValue, 10)
}

func (l *layout) drawChartBubbles(chart sheetplot.Chart, plot chartRect, scaleX, scaleY chartScale, largest float64) error {
	maxDiameter := min(plot.w, plot.h) * defaultBubbleDiameter * (chart.Bubbles.Scale / 100)
	if largest <= 0 || maxDiameter <= 0 {
		return nil
	}
	l.pdf.SetLineWidth(.6)
	for seriesIndex, series := range chart.Series {
		seriesColor := chartSeriesColor(series, seriesIndex)
		for i := range min(len(series.X), len(series.Values), len(series.BubbleSizes)) {
			if err := l.ctx.Err(); err != nil {
				return err
			}
			x, y, size := series.X[i], series.Values[i], series.BubbleSizes[i]
			if !x.Valid || !y.Valid || !chart.XAxis.Accepts(x.Number) || !chart.YAxis.Accepts(y.Number) ||
				!size.Valid || size.Number == 0 || size.Number < 0 && !chart.Bubbles.ShowNegative {
				continue
			}
			fraction := math.Abs(size.Number) / largest
			if !chart.Bubbles.SizeIsWidth {
				fraction = math.Sqrt(fraction)
			}
			diameter := maxDiameter * fraction
			centerX := plot.x + scaleX.unit(x.Number)*plot.w
			centerY := plot.y + (1-scaleY.unit(y.Number))*plot.h
			radius := diameter / 2
			if centerX+radius <= plot.x || centerX-radius >= plot.x+plot.w ||
				centerY+radius <= plot.y || centerY-radius >= plot.y+plot.h {
				continue
			}
			style := "F"
			if size.Number < 0 {
				style = "D"
			}
			color := seriesColor
			if chart.Bubbles.VaryColors && len(chart.Series) == 1 {
				color = sheetChartPalette[i%len(sheetChartPalette)]
			}
			color = chartPointColor(series, i, color)
			l.pdf.SetFillColor(color[0], color[1], color[2])
			l.pdf.SetStrokeColor(color[0], color[1], color[2])
			circle := slideEllipsePoints(centerX-radius, centerY-radius, diameter, diameter)
			l.pdf.Polygon(append(circle, circle[0]), style)
		}
	}
	return nil
}
