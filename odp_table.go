package docconvert

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/odf"
)

func odpRepeat(node *odf.Node, key string, limit int) (int, error) {
	count, err := strconv.Atoi(cmp.Or(node.Get("table:"+key), "1"))
	if err != nil || count <= 0 {
		return 0, ErrInvalidOfficeDocument
	}
	if count > limit {
		return 0, ErrOfficeTooLarge
	}
	return count, nil
}

// An Impress table is positioned in a frame, independent of spreadsheet
// print ranges. Its row and column sizes are relative to that frame.
func odpEdges(sizes []float64, extent float64) []float64 {
	total := 0.
	for _, size := range sizes {
		total += size
	}
	edges := make([]float64, len(sizes)+1)
	for i, size := range sizes {
		edges[i+1] = edges[i] + size*extent/total
	}
	return edges
}

func (s *odpDeck) table(l *layout, table *odf.Node, x, y, w, h float64) error {
	type row struct{ cells []*odf.Node }
	var rows []row
	var widths, heights []float64
	for _, col := range table.All("table:table-column") {
		count, err := odpRepeat(col, "number-columns-repeated", 4096-len(widths))
		if err != nil {
			return err
		}
		size := max(.1, odf.Points(s.Style(col)["style:column-width"], 1))
		for range count {
			widths = append(widths, size)
		}
	}
	for _, r := range table.All("table:table-row") {
		times, err := odpRepeat(r, "number-rows-repeated", 4096-len(rows))
		if err != nil {
			return err
		}
		var current row
		for _, cell := range r.Children {
			if cell.Name != "table:table-cell" && cell.Name != "table:covered-table-cell" {
				continue
			}
			count, err := odpRepeat(cell, "number-columns-repeated", min(4096-len(current.cells), s.cells/times))
			if err != nil {
				return err
			}
			s.cells -= count * times
			for range count {
				current.cells = append(current.cells, cell)
			}
		}
		for len(widths) < len(current.cells) {
			widths = append(widths, 1)
		}
		size := max(.1, odf.Points(s.Style(r)["style:row-height"], 1))
		for range times {
			rows = append(rows, current)
			heights = append(heights, size)
		}
	}
	columns, lines := odpEdges(widths, w), odpEdges(heights, h)
	for i, r := range rows {
		if err := l.ctx.Err(); err != nil {
			return err
		}
		for j, cell := range r.cells {
			if cell.Name == "table:covered-table-cell" {
				continue
			}
			cols, err := odpRepeat(cell, "number-columns-spanned", len(widths)-j)
			if err != nil {
				return err
			}
			rowspan, err := odpRepeat(cell, "number-rows-spanned", len(rows)-i)
			if err != nil {
				return err
			}
			x1, y1 := x+columns[j], y+lines[i]
			x2, y2 := x+columns[j+cols], y+lines[i+rowspan]
			style := s.Style(cell)
			if err := s.paint(l, nil, style, x1, y1, x2-x1, y2-y1); err != nil {
				return err
			}
			for _, edge := range []struct {
				name       string
				a, b, c, d float64
			}{
				{"left", x1, y1, x1, y2}, {"right", x2, y1, x2, y2}, {"top", x1, y1, x2, y1}, {"bottom", x1, y2, x2, y2},
			} {
				parts := strings.Fields(cmp.Or(style["fo:border-"+edge.name], style["fo:border"]))
				if len(parts) < 3 || parts[1] == "none" {
					continue
				}
				color := odpColor(parts[2])
				width := min(100, max(.2, odf.Points(parts[0], .5)))
				l.pdf.SaveGraphicsState()
				l.pdf.SetStrokeColor(color.R, color.G, color.B)
				l.pdf.SetLineWidth(width)
				if parts[1] == "dashed" {
					setLegacyStrokeDashes(&l.pdf, []float64{4, 3}, width)
				}
				l.pdf.Line(edge.a, edge.b, edge.c, edge.d)
				l.pdf.RestoreGraphicsState()
			}
			delete(style, "fo:background-color")
			if err := s.textBox(l, cell, style, x1, y1, x2-x1, y2-y1); err != nil {
				return err
			}
		}
	}
	return nil
}
