package docconvert

import (
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/legacyppt"
	"github.com/hanxi/docconvert/internal/slidegeom"
	"github.com/signintech/gopdf"
)

type pptCustomGeometry struct {
	Paths []struct {
		Width    int64  `xml:"w,attr"`
		Height   int64  `xml:"h,attr"`
		Stroke   *bool  `xml:"stroke,attr"`
		Fill     string `xml:"fill,attr"`
		Commands []struct {
			XMLName xml.Name
			Points  []struct {
				X string `xml:"x,attr"`
				Y string `xml:"y,attr"`
			} `xml:"pt"`
		} `xml:",any"`
	} `xml:"pathLst>path"`
}

// A freeform path has a local coordinate system independent of the shape's
// EMU bounds. Leave guide expressions and unsupported commands unrendered
// rather than interpreting a missing control point as (0,0).
func (geometry *pptCustomGeometry) paths() ([]slidegeom.Path, error) {
	budget := 65536
	var paths []slidegeom.Path
	for _, p := range geometry.Paths {
		if p.Width <= 0 || p.Height <= 0 || len(p.Commands) == 0 {
			return nil, nil
		}
		path := slidegeom.Path{NoFill: p.Fill == "none", NoStroke: p.Stroke != nil && !*p.Stroke}
		for i, command := range p.Commands {
			budget--
			if budget < 0 {
				return nil, ErrOfficeTooLarge
			}
			if i == 0 && command.XMLName.Local != "moveTo" {
				return nil, nil
			}
			var segment slidegeom.Segment
			n := 1
			switch command.XMLName.Local {
			case "moveTo":
				segment.Op = slidegeom.MoveTo
			case "lnTo":
				segment.Op = slidegeom.LineTo
			case "cubicBezTo":
				segment.Op, n = slidegeom.CubicTo, 3
			case "close":
				segment.Op, n = slidegeom.ClosePath, 0
			default:
				return nil, nil
			}
			if len(command.Points) != n {
				return nil, nil
			}
			for j, src := range command.Points {
				x, ex := strconv.ParseInt(src.X, 10, 64)
				y, ey := strconv.ParseInt(src.Y, 10, 64)
				if ex != nil || ey != nil {
					return nil, nil
				}
				segment.Points[j] = slidegeom.Point{X: float64(x) / float64(p.Width), Y: float64(y) / float64(p.Height)}
			}
			path.Segments = append(path.Segments, segment)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

type pptGuide struct {
	Name    string `xml:"name,attr"`
	Formula string `xml:"fmla,attr"`
}

func pptPolygon(form string, x, y, w, h float64, guides ...pptGuide) []gopdf.Point {
	switch form {
	case "roundRect":
		return slideRoundRectanglePoints(x, y, w, h)
	case "triangle", "flowChartExtract":
		return []gopdf.Point{{X: x + w/2, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}}
	case "rightArrow", "downArrow":
		// Draw along the positive X axis and transpose for a downward arrow.
		if form == "downArrow" {
			w, h = h, w
		}
		shaft, head := 0.5, 0.5
		for _, g := range guides {
			value, ok := strings.CutPrefix(g.Formula, "val ")
			if !ok {
				continue
			}
			n, err := strconv.ParseInt(value, 10, 32)
			if err != nil {
				continue
			}
			ratio := max(0, float64(n)/100000)
			switch g.Name {
			case "adj1":
				shaft = min(1, ratio)
			case "adj2":
				head = ratio
			}
		}
		neck := max(0, w-min(w, h)*head)
		inset := h * (1 - shaft) / 2
		pts := []gopdf.Point{{X: 0, Y: inset}, {X: neck, Y: inset}, {X: neck, Y: 0}, {X: w, Y: h / 2}, {X: neck, Y: h}, {X: neck, Y: h - inset}, {X: 0, Y: h - inset}}
		for i := range pts {
			if form == "downArrow" {
				pts[i].X, pts[i].Y = pts[i].Y, pts[i].X
			}
			pts[i].X += x
			pts[i].Y += y
		}
		return pts
	case "diamond":
		return []gopdf.Point{{X: x + w/2, Y: y}, {X: x + w, Y: y + h/2}, {X: x + w/2, Y: y + h}, {X: x, Y: y + h/2}}
	case "flowChartDelay":
		points := []gopdf.Point{{X: x, Y: y}}
		for i := range 25 {
			sin, cos := math.Sincos(float64(i-12) * math.Pi / 24)
			points = append(points, gopdf.Point{X: x + w*(1+cos)/2, Y: y + h*(1+sin)/2})
		}
		return append(points, gopdf.Point{X: x, Y: y + h})
	}
	return nil
}

type pptLineEnd struct {
	Kind   string `xml:"type,attr"`
	Width  string `xml:"w,attr"`
	Length string `xml:"len,attr"`
}

func (end pptLineEnd) arrow() legacyppt.Arrowhead {
	factor := func(value string) float64 {
		switch value {
		case "sm":
			return 2
		case "lg":
			return 5
		}
		return 3
	}
	arrow := legacyppt.Arrowhead{Width: factor(end.Width), Length: factor(end.Length)}
	switch end.Kind {
	case "triangle":
		arrow.Kind = legacyppt.TriangleArrowhead
	case "stealth":
		arrow.Kind = legacyppt.StealthArrowhead
	case "arrow":
		arrow.Kind = legacyppt.OpenArrowhead
	case "diamond":
		arrow.Kind = legacyppt.DiamondArrowhead
	case "oval":
		arrow.Kind = legacyppt.OvalArrowhead
	}
	return arrow
}

func (s pptShape) connector() bool {
	switch s.Geometry.Form {
	case "line", "straightConnector1", "bentConnector3":
		return true
	}
	return false
}

func (l *layout) pptConnector(shape pptShape, stroke pptTableStroke, x, y, w, h float64) {
	c := stroke.Color
	line := legacyppt.Element{Line: &legacyppt.LineStyle{Bands: []legacyppt.StrokeBand{{Width: 1}}}}
	line.Style.Stroke = uint32(c.r) | uint32(c.g)<<8 | uint32(c.b)<<16
	line.Style.StrokeWidth = stroke.Width
	line.Line.Start = shape.Stroke.Head.arrow()
	line.Line.End = shape.Stroke.Tail.arrow()
	line.Width, line.Height = w, h
	line.Line.Horizontal = shape.Transform != nil && shape.Transform.Extent.Height == 0
	line.Line.Vertical = shape.Transform != nil && shape.Transform.Extent.Width == 0
	if shape.Geometry.Form != "bentConnector3" {
		l.drawDecoratedLine(line, x, y)
		return
	}
	line.Width = w / 2
	line.Line.Horizontal = true
	tail := line.Line.End
	line.Line.End = legacyppt.Arrowhead{}
	l.drawDecoratedLine(line, x, y)
	line.Line.Start = legacyppt.Arrowhead{}
	line.Line.Horizontal, line.Line.Vertical = false, true
	l.drawDecoratedLine(line, x+w/2, y)
	line.Line.Horizontal, line.Line.Vertical = true, false
	line.Line.End = tail
	l.drawDecoratedLine(line, x+w/2, y+h)
}

// Explicit shape properties override the corresponding theme line property.
func (s pptShape) lineStyle(theme pptTableThemeContext) pptTableStroke {
	if s.Stroke.Hidden != nil {
		return pptTableStroke{}
	}
	var line pptTableStroke
	theme.applyBorder(&line, pptTableBorder{Ref: s.StrokeRef})
	if s.Stroke.Color.defined() {
		line.Color = theme.rgb(s.Stroke.Color, pptTableRGB{})
	}
	if s.Stroke.Width > 0 {
		line.Width = s.strokeWidth()
	} else if line.Width <= 0 {
		line.Width = 1
	}
	if !line.Color.ok && s.connector() && s.StrokeRef == nil {
		line.Color.ok = true
	}
	if grad := s.Stroke.Gradient; grad != nil && len(grad.Stops) > 0 {
		line.Color = theme.rgb(grad.Stops[len(grad.Stops)/2].pptPaint, pptTableRGB{})
	}
	return line
}

func (l *layout) pptGeometry(shape pptShape, x, y, w, h float64, grouped bool, theme pptTableThemeContext) error {
	line := shape.lineStyle(theme)
	if shape.connector() {
		if line.Color.ok {
			l.pptConnector(shape, line, x, y, w, h)
		}
		return nil
	}
	var fill pptTableRGB
	if shape.Fill != nil {
		fill = theme.rgb(*shape.Fill, pptTableRGB{})
	} else if shape.NoFill == nil && shape.FillRef != nil {
		fill = theme.solidFillRef(shape.FillRef)
	}
	if shape.CustomGeometry != nil {
		paths, err := shape.CustomGeometry.paths()
		if err != nil {
			return err
		}
		if len(paths) == 0 && grouped {
			return fmt.Errorf("unsupported custom PowerPoint group geometry")
		}
		style := slidePathStyle{width: line.Width, transparency: fill.transparency}
		if fill.ok {
			style.fill = &[3]uint8{fill.r, fill.g, fill.b}
		}
		if c := line.Color; c.ok {
			style.stroke = &[3]uint8{c.r, c.g, c.b}
		}
		return l.drawSlidePaths(paths, style, x, y, w, h)
	}
	form := shape.Geometry.Form
	if form == "" && shape.Placeholder != nil {
		form = "rect"
	}
	points := pptPolygon(form, x, y, w, h, shape.Geometry.Guides...)
	if grouped && len(points) == 0 && form != "" && form != "rect" && form != "ellipse" && form != "sun" {
		return fmt.Errorf("unsupported PowerPoint group shape %q", form)
	}
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	draw := func(paint string) {
		switch form {
		case "rect":
			l.pdf.RectFromUpperLeftWithStyle(x, y, w, h, paint)
		case "ellipse":
			drawSlideEllipse(&l.pdf, x, y, w, h, paint)
		case "sun":
			drawSlideEllipse(&l.pdf, x+w/4, y+h/4, w/2, h/2, paint)
			for i := range 8 {
				sn, cs := math.Sincos(float64(i) * math.Pi / 4)
				point := func(r, t float64) gopdf.Point { return gopdf.Point{X: x + w*(.5+cs*r-sn*t), Y: y + h*(.5+sn*r+cs*t)} }
				l.pdf.Polygon([]gopdf.Point{point(.5, 0), point(.29, .075), point(.29, -.075)}, paint)
			}
		default:
			if len(points) > 0 {
				l.pdf.Polygon(points, paint)
			}
		}
	}
	if fill.ok && fill.transparency < 1 {
		if fill.transparency > 0 {
			if err := l.pdf.SetTransparency(gopdf.Transparency{Alpha: 1 - fill.transparency, BlendModeType: gopdf.NormalBlendMode}); err != nil {
				return err
			}
		}
		l.pdf.SetFillColor(fill.r, fill.g, fill.b)
		draw("F")
		if fill.transparency > 0 {
			l.pdf.ClearTransparency()
		}
	}
	if c := line.Color; c.ok && c.transparency < 1 {
		l.pdf.SetStrokeColor(c.r, c.g, c.b)
		l.pdf.SetLineWidth(line.Width)
		draw("D")
	}
	return nil
}
