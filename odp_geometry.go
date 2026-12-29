package docconvert

import (
	"cmp"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/hanxi/docconvert/internal/legacyppt"
	"github.com/hanxi/docconvert/internal/odf"
	"github.com/hanxi/docconvert/internal/slidegeom"
	"github.com/signintech/gopdf"
)

func odpNumber(v string) float64 {
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || math.Abs(n) > 1e8 {
		return math.NaN()
	}
	return n
}

func odpArgs(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

func odpAngle(v string, unit float64) float64 {
	for _, a := range []struct {
		suffix string
		scale  float64
	}{
		{"grad", math.Pi / 200}, {"deg", math.Pi / 180}, {"rad", 1},
	} {
		if value, ok := strings.CutSuffix(v, a.suffix); ok {
			return odpNumber(value) * a.scale
		}
	}
	return odpNumber(v) * unit
}

// ODF applies operations in source order. Its positive rotation is
// counterclockwise and unitless rotation angles are expressed in radians.
func odpTransform(value string) (slidegeom.Matrix, error) {
	m := slidegeom.Translate(0, 0)
	for i := 0; strings.TrimSpace(value) != ""; i++ {
		if i > 64 || len(value) > 8192 {
			return m, ErrOfficeTooLarge
		}
		name, rest, ok := strings.Cut(value, "(")
		if !ok {
			return m, ErrInvalidOfficeDocument
		}
		args, tail, ok := strings.Cut(rest, ")")
		if !ok {
			return m, ErrInvalidOfficeDocument
		}
		value = tail
		a := odpArgs(args)
		length := func(v string) float64 {
			if n := odpNumber(v); !math.IsNaN(n) {
				return n
			}
			return odf.Points(v, math.NaN())
		}
		t := slidegeom.Translate(0, 0)
		name = strings.Trim(name, " ,\r\t\n")
		switch {
		case name == "translate" && (len(a) == 1 || len(a) == 2):
			t.X = length(a[0])
			if len(a) == 2 {
				t.Y = length(a[1])
			}
		case name == "scale" && (len(a) == 1 || len(a) == 2):
			t.A = odpNumber(a[0])
			t.D = t.A
			if len(a) == 2 {
				t.D = odpNumber(a[1])
			}
		case name == "rotate" && (len(a) == 1 || len(a) == 3):
			sin, cos := math.Sincos(odpAngle(a[0], 1))
			t.A, t.D, t.B, t.C = cos, cos, -sin, sin
			if len(a) == 3 {
				x, y := length(a[1]), length(a[2])
				t = slidegeom.Translate(x, y).Then(t).Then(slidegeom.Translate(-x, -y))
			}
		case name == "skewX" && len(a) == 1:
			t.C = math.Tan(odpAngle(a[0], 1))
		case name == "skewY" && len(a) == 1:
			t.B = math.Tan(odpAngle(a[0], 1))
		case name == "matrix" && len(a) == 6:
			t = slidegeom.Matrix{A: odpNumber(a[0]), B: odpNumber(a[1]), C: odpNumber(a[2]), D: odpNumber(a[3]), X: length(a[4]), Y: length(a[5])}
		default:
			return m, ErrInvalidOfficeDocument
		}
		m = t.Then(m)
		if !(max(math.Abs(m.A), math.Abs(m.B), math.Abs(m.C), math.Abs(m.D), math.Abs(m.X), math.Abs(m.Y)) <= 1e6) {
			return m, ErrInvalidOfficeDocument
		}
	}
	return m, nil
}

func odpRGB(value string) uint32 {
	c := odpColor(value)
	return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16
}

func (s *odpDeck) line(l *layout, n *odf.Node, m slidegeom.Matrix) error {
	st := s.Style(n)
	if st["draw:stroke"] == "none" || st["style:print-content"] == "false" {
		return nil
	}
	x1, y1 := m.Apply(odf.Points(n.Get("svg:x1"), 0), odf.Points(n.Get("svg:y1"), 0))
	x2, y2 := m.Apply(odf.Points(n.Get("svg:x2"), 0), odf.Points(n.Get("svg:y2"), 0))
	if !(max(math.Abs(x1), math.Abs(y1), math.Abs(x2), math.Abs(y2)) <= 12000) {
		return ErrInvalidOfficeDocument
	}
	line := &legacyppt.LineStyle{Horizontal: y1 == y2, Vertical: x1 == x2, ReverseX: x2 < x1, ReverseY: y2 < y1, Bands: []legacyppt.StrokeBand{{Width: 1}}}
	if st["draw:stroke"] == "dash" {
		line.Dashes = []float64{4, 3}
	}
	el := legacyppt.Element{Line: line, Width: math.Abs(x2 - x1), Height: math.Abs(y2 - y1)}
	el.Style.Stroke = odpRGB(st["svg:stroke-color"])
	el.Style.StrokeWidth = min(100, max(.25, odf.Points(st["svg:stroke-width"], 1)))
	mark := func(key string) legacyppt.Arrowhead {
		name := strings.ToLower(st[key])
		if name == "" || name == "none" {
			return legacyppt.Arrowhead{}
		}
		width := min(30, odf.Points(st[key+"-width"], 7)/max(2, el.Style.StrokeWidth))
		head := legacyppt.Arrowhead{Kind: legacyppt.TriangleArrowhead, Width: width, Length: width}
		switch {
		case strings.Contains(name, "open"):
			head.Kind = legacyppt.OpenArrowhead
		case strings.Contains(name, "diamond"):
			head.Kind = legacyppt.DiamondArrowhead
		case strings.Contains(name, "circle"):
			head.Kind = legacyppt.OvalArrowhead
		}
		return head
	}
	line.Start, line.End = mark("draw:marker-start"), mark("draw:marker-end")
	l.drawDecoratedLine(el, min(x1, x2), min(y1, y2))
	return s.textBox(l, n, st, min(x1, x2), min(y1, y2), el.Width, el.Height)
}

func (s *odpDeck) background(l *layout, style map[string]string, m slidegeom.Matrix) error {
	x, y := m.Apply(0, 0)
	return s.paint(l, nil, style, x, y, l.width, l.height)
}

func (s *odpDeck) geometry(l *layout, n *odf.Node, style map[string]string, x, y, w, h float64) error {
	var polygon []gopdf.Point
	name := strings.TrimPrefix(n.Name, "draw:")
	if name == "custom-shape" {
		g := n.Child("draw:enhanced-geometry")
		name = strings.TrimPrefix(g.Get("draw:type"), "ooxml-")
		if name == "non-primitive" || name == "" {
			return s.path(l, g, style, x, y, w, h)
		}
	}
	if n.Get("draw:corner-radius") != "" && name == "rect" {
		name = "roundRect"
	}
	switch name {
	case "frame", "rect", "rectangle", "text-box", "caption", "control":
	case "path", "polygon", "polyline":
		return s.path(l, n, style, x, y, w, h)
	case "ellipse", "circle":
		polygon = slideEllipsePoints(x, y, w, h)
	case "regular-polygon", "pentagon", "hexagon", "octagon", "star5", "star":
		count, _ := strconv.Atoi(n.Get("draw:corners"))
		if count == 0 {
			count = cmp.Or(map[string]int{"hexagon": 6, "octagon": 8}[name], 5)
		}
		if count < 3 || count > 256 {
			return ErrInvalidOfficeDocument
		}
		star := strings.HasPrefix(name, "star") || n.Get("draw:concave") == "true"
		if star {
			count *= 2
		}
		for i := range count {
			r := .5
			if star && i%2 == 1 {
				r = .22
			}
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(count))
			polygon = append(polygon, gopdf.Point{X: x + w*(.5+sin*r), Y: y + h*(.5-cos*r)})
		}
	default:
		switch name {
		case "round-rectangle":
			name = "roundRect"
		case "isosceles-triangle":
			name = "triangle"
		case "right-arrow":
			name = "rightArrow"
		}
		polygon = pptPolygon(name, x, y, w, h)
		if polygon == nil {
			if g := n.Child("draw:enhanced-geometry"); g != nil {
				return s.path(l, g, style, x, y, w, h)
			}
			l.warnings[OfficeLayoutChanged] = true
		}
	}
	if style["draw:shadow"] == "visible" {
		dx, dy := odf.Points(style["draw:shadow-offset-x"], 2), odf.Points(style["draw:shadow-offset-y"], 2)
		shadow := make([]gopdf.Point, len(polygon))
		for i, p := range polygon {
			shadow[i] = gopdf.Point{X: p.X + dx, Y: p.Y + dy}
		}
		st := map[string]string{"draw:fill": "solid", "draw:fill-color": cmp.Or(style["draw:shadow-color"], "#000000"), "draw:opacity": style["draw:shadow-opacity"]}
		if err := s.paint(l, shadow, st, x+dx, y+dy, w, h); err != nil {
			return err
		}
	}
	return s.paint(l, polygon, style, x, y, w, h)
}

func (s *odpDeck) paint(l *layout, polygon []gopdf.Point, st map[string]string, x, y, w, h float64) error {
	fill, stroke := st["draw:fill"], st["draw:stroke"]
	c := odpColor(cmp.Or(st["draw:fill-color"], st["fo:background-color"]))
	if fill == "none" && stroke == "none" {
		return nil
	}
	if fill == "" && stroke == "" && c.A == 0 {
		return nil
	}
	p := &l.pdf
	p.SaveGraphicsState()
	defer p.RestoreGraphicsState()
	paint := func(method string) {
		if len(polygon) > 0 {
			p.Polygon(polygon, method)
		} else {
			p.RectFromUpperLeftWithStyle(x, y, w, h, method)
		}
	}
	if fill != "none" {
		if fill == "gradient" || fill == "bitmap" {
			p.SaveGraphicsState()
			if len(polygon) > 0 {
				p.ClipPolygon(polygon)
			}
			var err error
			if fill == "gradient" {
				err = s.gradient(l, st, x, y, w, h)
			} else {
				n := s.defs[[2]string{"draw:fill-image", st["draw:fill-image-name"]}]
				var ok bool
				ok, err = s.picture(l, n, st, x, y, w, h)
				if !ok {
					l.warnings[OfficeLayoutChanged] = true
				}
			}
			p.RestoreGraphicsState()
			if err != nil {
				return err
			}
		} else if c.A != 0 {
			p.SetFillColor(c.R, c.G, c.B)
			alpha := min(1, max(0, odpFraction(st["draw:opacity"], 1)))
			if alpha < 1 {
				if err := p.SetTransparency(gopdf.Transparency{Alpha: alpha, BlendModeType: gopdf.NormalBlendMode}); err != nil {
					return err
				}
			}
			paint("F")
			if alpha < 1 {
				p.ClearTransparency()
			}
		}
	}
	if stroke != "" && stroke != "none" {
		color := odpColor(st["svg:stroke-color"])
		p.SetStrokeColor(color.R, color.G, color.B)
		width := min(100, max(.25, odf.Points(st["svg:stroke-width"], 1)))
		p.SetLineWidth(width)
		if stroke == "dash" {
			setLegacyStrokeDashes(p, []float64{4, 3}, width)
		}
		paint("D")
	}
	return nil
}

func (s *odpDeck) gradient(l *layout, style map[string]string, x, y, w, h float64) error {
	g := s.defs[[2]string{"draw:gradient", style["draw:fill-gradient-name"]}]
	if g == nil {
		l.warnings[OfficeLayoutChanged] = true
		return nil
	}
	first, last := odpRGB(g.Get("draw:start-color")), odpRGB(g.Get("draw:end-color"))
	alpha := min(1, max(0, odpFraction(style["draw:opacity"], 1)))
	stop := func(f float64, c uint32) legacyppt.GradientStop {
		return legacyppt.GradientStop{Position: f, Color: c, Transparency: 1 - alpha}
	}
	stops := []legacyppt.GradientStop{stop(0, last), stop(1, first)}
	switch g.Get("draw:style") {
	case "square", "rectangular", "radial", "ellipsoid":
		focus := func(v string) float64 { return min(1, max(0, odpFraction(v, .5))) }
		return l.drawRectangularFill(&legacyppt.RectangularGradient{FocusX: focus(g.Get("draw:cx")), FocusY: focus(g.Get("draw:cy")), Stops: stops}, x, y, w, h)
	case "axial":
		stops = []legacyppt.GradientStop{stop(0, last), stop(.5, first), stop(1, last)}
	}
	angle := odpAngle(cmp.Or(g.Get("draw:angle"), "0"), math.Pi/1800)
	if math.IsNaN(angle) {
		return ErrInvalidOfficeDocument
	}
	return l.drawLinearFill(&legacyppt.LinearGradient{Angle: angle * 180 / math.Pi, Stops: stops}, x, y, w, h)
}
