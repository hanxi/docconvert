package docconvert

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/odf"
	"github.com/hanxi/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
)

// Embedded ODF charts carry a local copy of their cell data. Resolve that
// table only, even if series definitions refer to another document.
func odfChart(root *odf.Node) (sheetplot.Chart, error) {
	var chart sheetplot.Chart
	node := root
	if node == nil {
		return chart, ErrInvalidOfficeDocument
	}
	if node.Name != "chart:chart" {
		charts := root.All("chart:chart")
		if len(charts) == 0 {
			return chart, sheetplot.ErrUnsupported
		}
		node = charts[0]
	}
	table := node.Child("table:table")
	if table == nil {
		return chart, fmt.Errorf("%w: no embedded chart data", sheetplot.ErrUnsupported)
	}
	styles := odfChartStyles{}
	if auto := root.Child("office:automatic-styles"); auto != nil {
		for _, n := range auto.Children {
			switch n.Name {
			case "style:style":
				styles[n.Get("style:name")] = n
			case "number:number-style", "number:currency-style", "number:percentage-style":
				styles["number:"+n.Get("style:name")] = n
			}
		}
	}
	plot := node.Child("chart:plot-area")
	props := styles.of(plot).Child("style:chart-properties")
	horizontal := props.Get("chart:vertical") == "true"
	chart.Kind = odfChartKind(node.Get("chart:class"), horizontal)
	if chart.Kind == "" {
		return chart, sheetplot.ErrUnsupported
	}
	styles.apply(&chart, node, plot, props)
	rows, paths, err := odfChartData(table)
	if err != nil {
		return chart, err
	}
	if len(rows) < 2 {
		return chart, sheetplot.ErrUnsupported
	}
	localTable := rows
	header := rows[0]
	rows = rows[1:]
	series := plot.All("chart:series")
	num := len(series)
	if num == 0 {
		num = max(len(header), len(rows[0])) - 1
	}
	if num < 1 {
		return chart, sheetplot.ErrUnsupported
	}
	if num > 256 || num > maxCells/len(rows) {
		return chart, ErrOfficeTooLarge
	}
	// Explicit ranges can be reordered, horizontal, or subsets of the local
	// table. References to the source workbook fall back to the cached
	// column order and are never resolved against an external document.
	rangeBudget := maxCells * 4
	name := table.Get("table:name")
	values := func(ref string) ([]string, error) {
		sheet, r, ok := odsRef(ref)
		if !ok || sheet != name || r.left < 1 || r.top < 1 || r.bottom > len(localTable) || r.right > 512 || r.top != r.bottom && r.left != r.right {
			return nil, nil
		}
		count := max(r.bottom-r.top, r.right-r.left) + 1
		if count > rangeBudget {
			return nil, ErrOfficeTooLarge
		}
		rangeBudget -= count
		data := make([]string, 0, count)
		for _, row := range localTable[r.top-1 : r.bottom] {
			for j := r.left - 1; j < r.right; j++ {
				v := ""
				if j < len(row) {
					v = row[j]
				}
				data = append(data, v)
			}
		}
		return data, nil
	}
	var categoryRef string
	for _, axis := range plot.All("chart:axis") {
		if axis.Get("chart:dimension") == "x" {
			categoryRef = axis.Child("chart:categories").Get("table:cell-range-address")
			break
		}
	}
	categories, err := values(categoryRef)
	if err != nil {
		return chart, err
	}
	if categories != nil && len(paths) > 0 {
		_, ref, ok := odsRef(categoryRef)
		if ok && ref.left == 1 && ref.right == 1 && ref.top >= 2 && ref.bottom <= len(paths)+1 {
			paths = paths[ref.top-2 : ref.bottom-1]
		} else {
			paths = nil
		}
	}
	for col := 1; col <= num; col++ {
		var ser sheetplot.ChartSeries
		var explicit, domain, bubbles []string
		dataCol := col
		if chart.XY() {
			dataCol++
		}
		headerCol := dataCol
		if chart.Kind == sheetplot.BubbleChart {
			headerCol++
		}
		if len(header) > headerCol {
			ser.Name = header[headerCol]
		}
		if len(series) >= col {
			s := series[col-1]
			explicit, err = values(s.Get("chart:values-cell-range-address"))
			if err != nil {
				return chart, err
			}
			if label, e := values(s.Get("chart:label-cell-address")); e != nil {
				return chart, e
			} else if len(label) > 0 {
				ser.Name = label[0]
			}

			if chart.XY() {
				domains := s.All("chart:domain")
				if len(domains) > 0 {
					domain, err = values(domains[len(domains)-1].Get("table:cell-range-address"))
					if err != nil {
						return chart, err
					}
				}
				if chart.Kind == sheetplot.BubbleChart && len(domains) > 1 {
					bubbles = explicit
					explicit, err = values(domains[0].Get("table:cell-range-address"))
					if err != nil {
						return chart, err
					}
				}
			}
			if err := styles.series(&chart, &ser, s, horizontal, max(len(rows), len(explicit))); err != nil {
				return chart, err
			}
		}
		if strings.TrimSpace(ser.Name) == "" && chart.Legend && !chart.Circular() {
			var source *odf.Node
			if len(series) >= col {
				source = series[col-1]
			}
			ser.Name = odfChartDefaultSeriesName(source, col)
		}
		count := len(rows)
		if explicit != nil {
			count = len(explicit)
		}
		if len(paths) == count && !chart.XY() {
			ser.CategoryLevels = paths
		}
		for i := range count {
			var row []string
			if i < len(rows) {
				row = rows[i]
			}
			var label, raw string
			if len(row) > 0 {
				label = row[0]
			}
			if len(row) > dataCol {
				raw = row[dataCol]
			}
			if i < len(categories) {
				label = categories[i]
			}
			if i < len(explicit) {
				raw = explicit[i]
			}
			ser.Categories = append(ser.Categories, label)
			if chart.XY() {
				if len(row) > 1 {
					label = row[1]
				}
				if i < len(domain) {
					label = domain[i]
				}
				n, ok := odsFloat(label)
				ser.X = append(ser.X, sheetplot.ChartValue{Number: n, Valid: ok})
			}
			if chart.Kind == sheetplot.BubbleChart {
				var sz sheetplot.ChartValue
				if len(row) > dataCol+1 {
					sz.Number, sz.Valid = odsFloat(row[dataCol+1])
				}
				if i < len(bubbles) {
					sz.Number, sz.Valid = odsFloat(bubbles[i])
				}
				ser.BubbleSizes = append(ser.BubbleSizes, sz)
			}
			n, ok := odsFloat(raw)
			ser.Values = append(ser.Values, sheetplot.ChartValue{Number: n, Valid: ok})
		}
		chart.Series = append(chart.Series, ser)
	}
	return chart, nil
}

// Calc falls back to the source column or row for an empty series name.
// Resolve only the coordinates. Never open a linked workbook to get a label.
func odfChartDefaultSeriesName(series *odf.Node, ordinal int) string {
	_, r, ok := odsRef(series.Get("chart:values-cell-range-address"))
	if ok {
		if r.left == r.right {
			if column, err := excelize.ColumnNumberToName(r.left); err == nil {
				return "Column " + column
			}
		} else if r.top == r.bottom {
			return "Row " + strconv.Itoa(r.top)
		}
	}
	return "Series " + strconv.Itoa(ordinal)
}

func odfChartKind(class string, horizontal bool) string {
	switch strings.TrimPrefix(class, "chart:") {
	case "circle", "pie":
		return sheetplot.PieChart
	case "ring":
		return sheetplot.DoughnutChart
	case "line":
		return sheetplot.LineChart
	case "area":
		return sheetplot.AreaChart
	case "radar", "filled-radar":
		return sheetplot.RadarChart
	case "bubble":
		return sheetplot.BubbleChart
	case "scatter":
		return sheetplot.ScatterChart
	case "bar":
		if horizontal {
			return sheetplot.BarChart
		}
		return sheetplot.ColumnChart
	}
	return ""
}

type odfChartStyles map[string]*odf.Node

func (styles odfChartStyles) of(n *odf.Node) *odf.Node {
	return styles[n.Get("chart:style-name")]
}

func (styles odfChartStyles) apply(chart *sheetplot.Chart, node, plot, props *odf.Node) {
	chart.Title = strings.TrimSpace(node.Child("chart:title").Text())
	legend := node.Child("chart:legend")
	chart.Legend = legend != nil
	chart.LegendDock = map[string]string{"start": "l", "end": "r", "top": "t", "bottom": "b", "top-end": "tr"}[legend.Get("chart:legend-position")]
	style := styles.of
	title := style(node.Child("chart:title")).Child("style:text-properties")
	chart.TitleFont = sheetplot.ChartFont{Family: strings.Trim(title.Get("fo:font-family"), "\"'"), Size: odf.Points(title.Get("fo:font-size"), 0), Bold: title.Get("fo:font-weight") == "bold", Italic: title.Get("fo:font-style") == "italic"}
	chart.LabelSize = odf.Points(style(legend).Child("style:text-properties").Get("fo:font-size"), 0)
	frame := style(node).Child("style:graphic-properties")
	chart.NoFill = frame.Get("draw:fill") == "none"
	chart.NoBorder = frame.Get("draw:stroke") == "none"
	wall := style(plot.Child("chart:wall")).Child("style:graphic-properties")
	chart.NoPlotBorder = wall.Get("draw:stroke") != "solid"
	if c := odsColor(wall.Get("draw:fill-color")); c.A != 0 && wall.Get("draw:fill") != "none" {
		chart.PlotFill = &[3]uint8{c.R, c.G, c.B}
	}
	if angle, ok := odsFloat(props.Get("chart:angle-offset")); ok {
		chart.FirstSlice = 90 - angle
	}
	if gap, ok := odsFloat(props.Get("chart:gap-width")); ok && gap >= 0 && gap <= 500 {
		chart.BarGap = &gap
	}
	chart.Stacked = props.Get("chart:stacked") == "true"
	chart.Percent = props.Get("chart:percentage") == "true"
	chart.Stacked = chart.Stacked || chart.Percent
	chart.FillRadar = node.Get("chart:class") == "chart:filled-radar"
	chart.Bubbles.Scale = 100
	if chart.Kind == sheetplot.DoughnutChart {
		chart.HolePercent = 50
	}
	for _, axis := range plot.All("chart:axis") {
		attr := styles[axis.Get("chart:style-name")].Child("style:chart-properties")
		a := sheetplot.ChartAxis{NumberFormat: styles.numberFormat(axis), Reverse: attr.Get("chart:reverse-direction") == "true"}
		if attr.Get("chart:logarithmic") == "true" {
			a.LogBase = 10
		}
		a.Min, a.FixedMin = odsFloat(attr.Get("chart:minimum"))
		a.Max, a.FixedMax = odsFloat(attr.Get("chart:maximum"))
		// The plot's saved sizes and inter-group gap can be defined on an
		// axis independently of the chart legend and plot-area style.
		if labelSize := odf.Points(style(axis).Child("style:text-properties").Get("fo:font-size"), 0); labelSize > 0 {
			chart.LabelSize = labelSize
		}
		if gap, ok := odsFloat(attr.Get("chart:gap-width")); ok && gap >= 0 && gap <= 500 {
			chart.BarGap = &gap
		}
		if step, ok := odsFloat(attr.Get("chart:interval-major")); ok && step > 0 {
			a.MajorUnit = step
		}
		stroke := func(n *odf.Node) *sheetplot.ChartStroke {
			g := style(n).Child("style:graphic-properties")
			c := odsColor(g.Get("svg:stroke-color"))
			if c.A == 0 || g.Get("draw:stroke") == "none" {
				return nil
			}
			return &sheetplot.ChartStroke{Color: [3]uint8{c.R, c.G, c.B}, Width: min(16, max(.2, odf.Points(g.Get("svg:stroke-width"), .35)))}
		}
		a.HideGridlines = axis.Child("chart:grid") == nil
		a.HideLine = style(axis).Child("style:graphic-properties").Get("draw:stroke") == "none"
		a.Line = stroke(axis)
		a.Grid = stroke(axis.Child("chart:grid"))
		title := axis.Child("chart:title").Text()
		switch axis.Get("chart:dimension") {
		case "x":
			if chart.Kind == sheetplot.RadarChart {
				// ODF's polar axis advances counterclockwise. The painter
				// numbers its spokes clockwise from twelve o'clock.
				a.Reverse = !a.Reverse
				chart.HideRadarLabels = attr.Get("chart:display-label") == "false"
			}
			chart.XTitle = title
			chart.XAxis = a
		case "y":
			chart.YTitle = title
			chart.YAxis = a
		}
	}
}

func (styles odfChartStyles) series(chart *sheetplot.Chart, ser *sheetplot.ChartSeries, s *odf.Node, horizontal bool, limit int) error {
	graphic := styles[s.Get("chart:style-name")].Child("style:graphic-properties")
	if c := odsColor(graphic.Get("draw:fill-color")); c.A != 0 {
		ser.Color = [3]uint8{c.R, c.G, c.B}
		ser.HasColor = true
	}
	ser.Kind = odfChartKind(s.Get("chart:class"), horizontal)
	if ser.Kind == "" {
		ser.Kind = chart.Kind
	}
	if ser.Kind != chart.Kind && !chart.XY() && !chart.Circular() {
		chart.Kind = sheetplot.ComboChart
	}
	serProps := styles[s.Get("chart:style-name")].Child("style:chart-properties")
	ser.ValueFormat = styles.numberFormat(s)
	ser.ShowValue = serProps.Get("chart:data-label-number") == "value"
	ser.LineWidth = min(50, max(0, odf.Points(graphic.Get("svg:stroke-width"), 0)))
	if ser.Kind == sheetplot.LineChart || ser.Kind == sheetplot.ScatterChart {
		ser.NoLine = graphic.Get("draw:stroke") == "none"
		if c := odsColor(graphic.Get("svg:stroke-color")); c.A != 0 {
			ser.Color = [3]uint8{c.R, c.G, c.B}
			ser.HasColor = true
		}
	}
	index := 0
	for _, point := range s.Children {
		if point.Name != "chart:data-point" {
			continue
		}
		repeat := 1
		if raw := point.Get("chart:repeated"); raw != "" {
			count, e := strconv.Atoi(raw)
			if e != nil || count < 1 || count > maxCells-index {
				return ErrOfficeTooLarge
			}
			repeat = count
		}
		c := odsColor(styles.of(point).Child("style:graphic-properties").Get("draw:fill-color"))
		if c.A != 0 {
			if ser.PointColors == nil {
				ser.PointColors = map[int][3]uint8{}
			}
			for i := index; i < min(index+repeat, limit); i++ {
				ser.PointColors[i] = [3]uint8{c.R, c.G, c.B}
			}
		}
		index += repeat
	}
	ser.Markers = serProps.Get("chart:symbol-type") == "automatic"
	if chart.Kind == sheetplot.ScatterChart {
		chart.LinkScatterPoints = graphic.Get("draw:stroke") != "none"
	}

	return nil
}

func odfChartData(table *odf.Node) ([][]string, [][]string, error) {
	var rows [][]string
	// Calc's local cache stores the complete category path as text:list
	// beside a flattened text:p. office:value may hold just the parent.
	var hierarchy []xlsxChartDatum
	remainingLevels := maxCells
	remaining := maxCells
	for _, r := range table.All("table:table-row") {
		var row, levels []string
		for _, cell := range r.Children {
			if cell.Name != "table:table-cell" && cell.Name != "table:covered-table-cell" {
				continue
			}
			n, err := odsCount(cell, "number-columns-repeated", min(512, remaining))
			if err != nil || len(row)+n > 512 || n > remaining {
				return nil, nil, ErrOfficeTooLarge
			}
			remaining -= n
			v := cell.Get("office:value")
			if len(row) == 0 && len(rows) > 0 {
				if list := cell.Child("text:list"); list != nil {
					for _, item := range list.Children {
						if item.Name != "text:list-item" {
							continue
						}
						if len(levels) >= 16 {
							return nil, nil, ErrOfficeTooLarge
						}
						levels = append(levels, item.Child("text:p").Text())
					}
					if len(levels) > 0 {
						v = cell.Child("text:p").Text()
					}
				}
			}
			if v == "" {
				v = cell.Child("text:p").Text()
			}
			for range n {
				row = append(row, v)
			}
		}
		times, err := odsCount(r, "number-rows-repeated", maxCells-len(rows))
		if err != nil || times > maxCells-len(rows) || times-1 > remaining/max(1, len(row)) {
			return nil, nil, ErrOfficeTooLarge
		}
		remaining -= (times - 1) * len(row)
		if len(levels) > 0 {
			if times > remainingLevels/len(levels) {
				return nil, nil, ErrOfficeTooLarge
			}
			remainingLevels -= times * len(levels)
		}
		for range times {
			// The common case is a flat cache; do not allocate a parallel
			// hierarchy when the first category has no parent labels.
			if (len(rows) == 1 && len(levels) >= 2) || len(hierarchy) > 0 {
				hierarchy = append(hierarchy, xlsxChartDatum{Levels: levels})
			}
			rows = append(rows, row)
		}
	}

	if len(hierarchy) == 0 {
		return rows, nil, nil
	}
	for _, entry := range hierarchy {
		if len(entry.Levels) != len(hierarchy[0].Levels) {
			return rows, nil, nil
		}
	}
	normalized, err := chartCategoryPaths(hierarchy)
	if err != nil {
		return nil, nil, err
	}
	paths := make([][]string, len(normalized))
	for i, point := range normalized {
		paths[i] = point.Levels
	}
	return rows, paths, nil
}

// Axis and series formats are independent of the worksheet display text.
// Translate the numeric pattern to the format used by the chart painter.
func (styles odfChartStyles) numberFormat(n *odf.Node) string {
	data := styles["number:"+styles.of(n).Get("style:data-style-name")]
	if data == nil {
		return ""
	}
	var b strings.Builder
	for _, child := range data.Children {
		switch child.Name {
		case "number:currency-symbol", "number:text":
			literal := child.Text()
			if len(literal) > 32 || strings.ContainsAny(literal, "\";") {
				return ""
			}
			if literal == "%" {
				b.WriteByte('%')
			} else if literal != "" {
				b.WriteString("\"" + literal + "\"")
			}
		case "number:number":
			places, err := strconv.Atoi(child.Get("number:decimal-places"))
			if err != nil || places < 0 || places > 20 {
				return ""
			}
			if child.Get("number:grouping") == "true" || child.Child("number:embedded-text").Get("number:position") == "3" {
				b.WriteString("#,##")
			}
			b.WriteByte('0')
			if places > 0 {
				b.WriteByte('.')
				b.WriteString(strings.Repeat("0", places))
			}
		}
		if b.Len() > 255 {
			return ""
		}
	}
	return b.String()
}
