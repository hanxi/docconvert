// Package sheetplot defines the data and placement of spreadsheet charts.
package sheetplot

import "errors"

var ErrUnsupported = errors.New("unsupported spreadsheet chart feature")

const (
	ColumnChart   = "column"
	BarChart      = "bar"
	LineChart     = "line"
	PieChart      = "pie"
	DoughnutChart = "doughnut"
	ComboChart    = "combo"
	ScatterChart  = "scatter"
	BubbleChart   = "bubble"
	AreaChart     = "area"
	RadarChart    = "radar"
)

// ChartAnchor locates an embedded chart using one-based worksheet coordinates.
// Fractions use 1024 parts of a column and 256 parts of a row.
type ChartAnchor struct {
	Left, Top, Right, Bottom    int
	LeftFraction, RightFraction int
	TopFraction, BottomFraction int
}

type Chart struct {
	PlotFill                    *[3]uint8
	Kind, Title, XTitle, YTitle string
	Anchor                      *ChartAnchor
	DrawOrder                   int
	Series                      []ChartSeries
	Stacked, Percent, Legend    bool
	CategoriesOnTicks           bool
	SingleLevelLabels           bool
	LegendPosition              *ChartLegendPosition
	LegendDock                  string // l, r, t, b or tr for automatic placement.
	TitleFont                   ChartFont
	LabelSize                   float64
	BarGap                      *float64 // Gap between groups as a percentage of one bar's width.
	NoFill, NoBorder            bool
	NoPlotBorder                bool
	LinkScatterPoints           bool
	HideScatterMarkers          bool
	Bubbles                     BubbleSettings
	FillRadar, HideRadarLabels  bool
	FirstSlice, HolePercent     float64
	EmptyCells                  string
	XAxis, YAxis                ChartAxis
	DateAxis                    *ChartDateAxis
	Width, Height               float64
}

type BubbleSettings struct {
	Scale        float64 // Percentage of the default diameter.
	SizeIsWidth  bool
	ShowNegative bool
	VaryColors   bool
}

func (c Chart) XY() bool { return c.Kind == ScatterChart || c.Kind == BubbleChart }

// ChartLegendPosition places the legend relative to the chart frame.
// A zero width or height lets the renderer size the entries.
type ChartLegendPosition struct {
	X, Y          float64
	Width, Height float64 // points
	Vertical      bool
}

// ChartFont uses points in the chart's unscaled coordinate system.
type ChartFont struct {
	Family       string
	Size         float64
	Bold, Italic bool
}

type ChartSeries struct {
	Kind                       string
	Name                       string
	Categories                 []string
	CategoryLevels             [][]string // Outer to inner labels for each category.
	Values, X                  []ChartValue
	BubbleSizes                []ChartValue
	Color                      [3]uint8
	HasColor                   bool
	FillTransparency           float64 // 0 for solid series, 1 for fully transparent.
	LineWidth                  float64 // positive for a saved stroke, in points
	NoLine                     bool
	PointColors                map[int][3]uint8
	ShowValue                  bool
	ValueFormat, ValuePosition string
	Markers                    bool
	Marker                     *ChartMarker // Explicit series marker, including a saved "none".
}

type MarkerShape uint8

const (
	MarkerNone MarkerShape = iota
	MarkerSquare
	MarkerDiamond
	MarkerTriangle
	MarkerX
	MarkerStar
	MarkerShortBar
	MarkerLongBar
	MarkerCircle
	MarkerPlus
)

type ChartMarker struct {
	Shape                MarkerShape
	Size                 float64 // Points.
	Stroke, Fill         [3]uint8
	HideStroke, HideFill bool
}

type ChartValue struct {
	Number float64
	Valid  bool
}

type ChartStroke struct {
	Color [3]uint8
	Width float64
}

type ChartAxis struct {
	Line, Grid         *ChartStroke
	HideLine           bool
	Min, Max           float64
	FixedMin, FixedMax bool
	Reverse            bool
	NumberFormat       string
	HideGridlines      bool
	MajorUnit          float64 // Exponent interval on a logarithmic axis. Zero selects it automatically.
	LogBase            float64 // Zero selects a linear scale.
}

func (a ChartAxis) Accepts(value float64) bool { return a.LogBase == 0 || value > 0 }

type DateUnit uint8

const (
	DateDays DateUnit = iota
	DateMonths
	DateYears
)

// ChartDateAxis holds the saved date-axis settings. Bounds are counts in the
// base unit from the workbook's date system. MajorUnit is independent.
type ChartDateAxis struct {
	Min, Max            float64
	FixedMin, FixedMax  bool
	Between, Date1904   bool
	Major               int // Zero lets the renderer choose an interval.
	BaseUnit, MajorUnit DateUnit
	LabelFormat         string
}

func (c Chart) Circular() bool { return c.Kind == PieChart || c.Kind == DoughnutChart }
