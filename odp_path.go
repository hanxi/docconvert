package docconvert

import (
	"math"
	"strings"

	"github.com/hanxi/docconvert/internal/odf"
	"github.com/hanxi/docconvert/internal/slidegeom"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

func (s *odpDeck) path(l *layout, n *odf.Node, style map[string]string, x, y, w, h float64) error {
	if n == nil {
		l.warnings[OfficeLayoutChanged] = true
		return nil
	}
	data := n.Get("svg:d")
	switch n.Name {
	case "draw:enhanced-geometry":
		data = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(n.Get("draw:enhanced-path")), "N"))
	case "draw:polygon", "draw:polyline":
		data = "M" + n.Get("draw:points")
		if n.Name == "draw:polygon" {
			data += " Z"
		}
	}
	s.paths -= len(data)
	if len(data) > 256<<10 || s.paths < 0 {
		return ErrOfficeTooLarge
	}
	view := odpArgs(n.Get("svg:viewBox"))
	if sub := odpArgs(n.Get("drawooo:sub-view-size")); len(sub) >= 2 {
		view = []string{"0", "0", sub[0], sub[1]}
	}
	path, ok := odpPath(data, view)
	if !ok {
		l.warnings[OfficeLayoutChanged] = true
		return nil
	}
	st := slidePathStyle{width: min(100, max(.25, odf.Points(style["svg:stroke-width"], 1))), transparency: 1 - max(0, min(1, odpFraction(style["draw:opacity"], 1)))}
	if style["draw:fill"] != "none" && style["draw:fill-color"] != "" {
		st.fill = legacyPathColor(odpRGB(style["draw:fill-color"]))
	}
	if style["draw:stroke"] != "none" {
		st.stroke = legacyPathColor(odpRGB(style["svg:stroke-color"]))
	}
	if style["draw:stroke"] == "dash" {
		st.dashes = []float64{4, 3}
	}
	return l.drawSlidePaths([]slidegeom.Path{path}, st, x, y, w, h)
}

// Compile SVG paths into the normalized paths shared with PPTX. Preserve curves
// (including elliptical arcs) and compound fills when drawing PDF vectors.
func odpPath(data string, view []string) (out slidegeom.Path, ok bool) {
	if data == "" || len(view) != 4 || strings.ContainsAny(data, "?$") {
		return out, false
	}
	x, y, w, h := odpNumber(view[0]), odpNumber(view[1]), odpNumber(view[2]), odpNumber(view[3])
	if !(w > 0 && h > 0) || math.IsNaN(x+y) {
		return out, false
	}
	defer func() {
		if recover() != nil {
			out = slidegeom.Path{}
			ok = false
		}
	}()
	cursor := oksvg.PathCursor{ErrorMode: oksvg.StrictErrorMode}
	if err := cursor.CompilePath(data); err != nil || len(cursor.Path) > 256<<10 {
		return out, false
	}
	p := cursor.Path
	var prev slidegeom.Point
	for len(p) > 0 {
		cmd := rasterx.PathCommand(p[0])
		p = p[1:]
		var seg slidegeom.Segment
		count := 1
		switch cmd {
		case rasterx.PathMoveTo:
			seg.Op = slidegeom.MoveTo
		case rasterx.PathLineTo:
			seg.Op = slidegeom.LineTo
		case rasterx.PathCubicTo:
			seg.Op = slidegeom.CubicTo
			count = 3
		case rasterx.PathQuadTo:
			seg.Op = slidegeom.CubicTo
			count = 2
		case rasterx.PathClose:
			seg.Op = slidegeom.ClosePath
			count = 0
		default:
			return out, false
		}
		for i := range count {
			q := slidegeom.Point{X: (float64(p[0])/64 - x) / w, Y: (float64(p[1])/64 - y) / h}
			if !(math.Abs(q.X) <= 100 && math.Abs(q.Y) <= 100) {
				return out, false
			}
			seg.Points[i] = q
			p = p[2:]
		}
		if cmd == rasterx.PathQuadTo {
			q, end := seg.Points[0], seg.Points[1]
			seg.Points[0] = slidegeom.Point{X: (prev.X + 2*q.X) / 3, Y: (prev.Y + 2*q.Y) / 3}
			seg.Points[1] = slidegeom.Point{X: (end.X + 2*q.X) / 3, Y: (end.Y + 2*q.Y) / 3}
			seg.Points[2] = end
			count = 3
		}
		if count > 0 {
			prev = seg.Points[count-1]
		}
		out.Segments = append(out.Segments, seg)
	}
	return out, len(out.Segments) > 1
}
