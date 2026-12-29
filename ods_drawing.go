package docconvert

import (
	"encoding/xml"
	"errors"

	"github.com/hanxi/docconvert/internal/odf"
	"github.com/hanxi/docconvert/internal/slidegeom"
)

type odsDrawing struct {
	node *odf.Node
	x, y int
}

func (s *odsSheet) readDrawings(parent *odf.Node, x, y int) error {
	for _, n := range parent.Children {
		s.bookODF.work--
		if s.bookODF.work < 0 {
			return ErrOfficeTooLarge
		}
		switch n.Name {
		case "draw:frame", "draw:rect", "draw:ellipse", "draw:custom-shape", "draw:control", "draw:line", "draw:path", "draw:polygon", "draw:polyline", "draw:circle":
			if len(s.draws) >= maxSheetDrawings {
				return ErrOfficeTooLarge
			}
			s.draws = append(s.draws, odsDrawing{n, x, y})
		case "draw:g", "draw:a":
			if err := s.readDrawings(n, x, y); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *odsSheet) drawingsODS() error {
	if len(s.draws) == 0 {
		return nil
	}
	if s.bookODF.art == nil {
		s.bookODF.art = newODFDrawings(s.bookODF.Document)
	}
	art := s.bookODF.art
	m := &s.metadata
	for order, draw := range s.draws {
		if err := s.l.ctx.Err(); err != nil {
			return err
		}
		n := draw.node
		style := s.bookODF.Style(n)
		if art.hiddenLayers[n.Get("draw:layer")] || style["style:print-content"] == "false" || n.Get("draw:display") == "none" {
			continue
		}
		a := sheetDrawingAnchor{XMLName: xml.Name{Local: "oneCellAnchor"}}
		a.From.Column, a.From.Row = draw.x-1, draw.y-1
		point := func(key string) int64 { return int64(odf.Points(n.Get("svg:"+key), 0) * emuPerPoint) }
		a.From.ColumnEMU, a.From.RowEMU = max(0, point("x")), max(0, point("y"))
		a.Extent.Width, a.Extent.Height = point("width"), point("height")
		if n.Name == "draw:line" {
			x1, y1, x2, y2 := point("x1"), point("y1"), point("x2"), point("y2")
			a.From.ColumnEMU, a.From.RowEMU = max(0, min(x1, x2)), max(0, min(y1, y2))
			a.Extent.Width = max(1, max(x1, x2)-min(x1, x2))
			a.Extent.Height = max(1, max(y1, y2)-min(y1, y2))
		}
		if a.Extent.Width <= 0 || a.Extent.Height <= 0 {
			_, end, ok := odsRef(n.Get("table:end-cell-address"))
			if !ok {
				s.l.warnings[OfficeLayoutChanged] = true
				continue
			}
			a.XMLName.Local = "twoCellAnchor"
			a.To.Column, a.To.Row = end.right-1, end.bottom-1
			a.To.ColumnEMU = int64(odf.Points(n.Get("table:end-x"), 0) * emuPerPoint)
			a.To.RowEMU = int64(odf.Points(n.Get("table:end-y"), 0) * emuPerPoint)
		}
		pos, err := a.worksheetAnchor(nil, s.name, m)
		if err != nil {
			return err
		}
		if obj := n.Child("draw:object"); obj != nil {
			root, err := s.bookODF.Object(obj)
			if err == nil {
				chart, e := odfChart(root)
				if e == nil {
					for _, series := range chart.Series {
						s.bookODF.work -= len(series.Values)
					}
					if s.bookODF.work < 0 {
						return ErrOfficeTooLarge
					}
					chart.Anchor = &pos
					chart.DrawOrder = order
					m.charts = append(m.charts, chart)
					continue
				}
				err = e
			}
			if errors.Is(err, ErrOfficeTooLarge) || errors.Is(err, odf.ErrLimit) {
				return err
			}
		}
		// Keep cell anchoring and pagination here. The common drawing
		// renderer owns shapes, images, controls, MathML and text frames.
		object := &worksheetMarkupDrawing{paint: func(l *layout, r chartRect, scale float64) error {
			transform := slidegeom.Translate(r.x, r.y).Then(slidegeom.Matrix{A: scale, D: scale})
			w, h := r.w/scale, r.h/scale
			return l.drawSlideShape(transform, w, h, min(100, odf.Points(style["svg:stroke-width"], 1)), func(layer *layout, x, y float64) error {
				return art.artwork(layer, n, style, x, y, w, h)
			})
		}}
		m.markupDrawings = append(m.markupDrawings, worksheetDrawing{anchor: &pos, markup: object, order: order})
	}
	return nil
}
