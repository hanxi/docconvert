package docconvert

import (
	"math"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/odf"
)

// Only descend through table wrappers. Nested tables and their rows belong
// to the enclosing cell's own layout and must not change the outer grid.
func odtTableNodes(n *odf.Node, name string) []*odf.Node {
	if n == nil {
		return nil
	}
	var result []*odf.Node
	for _, c := range n.Children {
		switch c.Name {
		case name:
			result = append(result, c)
		case "table:table-header-rows", "table:table-rows", "table:table-header-columns", "table:table-columns", "table:table-row-group", "table:table-column-group":
			if c.Get("table:display") != "false" {
				result = append(result, odtTableNodes(c, name)...)
			}
		}
	}
	return result
}

func odtRepeat(n *odf.Node, kind string, maxCount int) (int, error) {
	value := n.Get("table:number-" + kind)
	if value == "" {
		value = "1"
	}
	count, err := strconv.Atoi(value)
	if err != nil || count < 1 || count > maxCount {
		return 0, ErrOfficeTooLarge
	}
	return count, nil
}

func (r *odtReader) table(n *odf.Node, f odtFlow) ([]legacydoc.Block, error) {
	rows := odtTableNodes(n, "table:table-row")
	style := r.Style(n)
	if style["table:display"] == "false" || n.Get("table:print") == "false" {
		return nil, nil
	}
	maxWidth := f.width
	offset := odf.Points(style["fo:margin-left"], 0)
	width := odf.Points(style["style:width"], maxWidth-offset)
	if rel := style["style:rel-width"]; strings.HasSuffix(rel, "%") {
		width = odtSize(rel, maxWidth)
	}
	width = min(width, maxWidth-offset)
	switch style["table:align"] {
	case "center":
		offset = (maxWidth - width) / 2
	case "right":
		offset = maxWidth - width
	}
	if width <= 0 {
		return nil, ErrInvalidOfficeDocument
	}

	// Resolve the relative and absolute column lengths into a single grid.
	const maxCols = 1024
	var weights []float64
	var defaults []string
	for _, col := range odtTableNodes(n, "table:table-column") {
		count, err := odtRepeat(col, "columns-repeated", maxCols-len(weights))
		if err != nil {
			return nil, err
		}
		p := r.Style(col)
		weight := odf.Points(p["style:column-width"], 0)
		if weight <= 0 {
			rel, err := strconv.Atoi(strings.TrimSuffix(p["style:rel-column-width"], "*"))
			weight = 1
			if err == nil && rel > 0 {
				weight = float64(rel)
			}
		}
		for range count {
			weights = append(weights, weight)
			defaults = append(defaults, col.Get("table:default-cell-style-name"))
		}
	}
	if len(weights) == 0 {
		for _, row := range rows {
			columns := 0
			for _, cell := range row.Children {
				if cell.Name != "table:table-cell" && cell.Name != "table:covered-table-cell" {
					continue
				}
				count, err := odtRepeat(cell, "columns-repeated", maxCols-columns)
				if err != nil {
					return nil, err
				}
				columns += count
			}
			for len(weights) < columns {
				weights = append(weights, 1)
				defaults = append(defaults, "")
			}
		}
	}
	if len(weights) == 0 {
		return nil, nil
	}
	var sum, at float64
	for _, weight := range weights {
		sum += weight
	}
	edges := []int{int(math.Round(offset * 20))}
	for _, weight := range weights {
		at += weight
		edge := int(math.Round((offset + width*at/sum) * 20))
		if edge <= edges[len(edges)-1] {
			return nil, ErrInvalidOfficeDocument
		}
		edges = append(edges, edge)
	}
	var result []legacydoc.Block
	ongoing := make([]int, len(weights))
	headingCount := len(odtTableNodes(n.Child("table:table-header-rows"), "table:table-row"))
	headingEnd := 0
	for rowIndex, row := range rows {
		if v := row.Get("table:visibility"); v == "collapse" || v == "filter" {
			continue
		}
		repeats, err := odtRepeat(row, "rows-repeated", min(r.blocks, 50000))
		if err != nil {
			return nil, err
		}
		r.blocks -= repeats
		for range repeats {
			b, err := r.row(row, f, edges, defaults, ongoing)
			if err != nil {
				return nil, err
			}
			if len(b.Cells) > 0 {
				if rowIndex < headingCount {
					headingEnd++
				} else if headingEnd > 0 {
					b.RepeatRows = result[:headingEnd:headingEnd]
				}
				result = append(result, b)
			}
		}
	}
	return result, nil
}

func (r *odtReader) row(row *odf.Node, f odtFlow, edges []int, defaults []string, ongoing []int) (legacydoc.Block, error) {
	style := r.Style(row)
	b := legacydoc.Block{RowHeight: odf.Points(style["style:min-row-height"], 0), CellEdges: []int{edges[0]}}
	if h := odf.Points(style["style:row-height"], 0); h > 0 && style["style:use-optimal-row-height"] != "true" {
		b.RowHeight = -h
	}
	index, covered := 0, 0
	for _, c := range row.Children {
		if c.Name != "table:table-cell" && c.Name != "table:covered-table-cell" {
			continue
		}
		count, err := odtRepeat(c, "columns-repeated", min(r.cells, len(defaults)-index))
		if err != nil {
			return b, err
		}
		r.cells -= count
		for range count {
			col := index
			index++
			if col < covered {
				continue
			}
			span, err := odtRepeat(c, "columns-spanned", len(defaults)-col)
			if err != nil {
				return b, err
			}
			covered = col + span
			name := c.Get("table:style-name")
			if name == "" {
				name = row.Get("table:default-cell-style-name")
			}
			if name == "" {
				name = defaults[col]
			}
			props := r.Named("table-cell", name)
			w := float64(edges[covered]-edges[col]) / 20
			padding := func(side string) float64 { return max(0, min(w/4, odtSide(props, "fo:padding", side, 1.5))) }
			cell := legacydoc.CellStyle{Background: odtColor(props["fo:background-color"]), Top: odtRule(props, "top"), Right: odtRule(props, "right"), Bottom: odtRule(props, "bottom"), Left: odtRule(props, "left"), Vertical: props["style:vertical-align"],
				PaddingLeft: padding("left"), PaddingRight: padding("right"),
				PaddingTop: padding("top"), PaddingBottom: padding("bottom")}
			var content []legacydoc.Block
			if c.Name == "table:table-cell" {
				rows, err := odtRepeat(c, "rows-spanned", 50000)
				if err != nil {
					return b, err
				}
				ongoing[col] = rows - 1
				if rows > 1 {
					cell.Bottom = legacydoc.ParagraphRule{}
				}
				content, err = r.content(c, odtFlow{width: w - cell.PaddingLeft - cell.PaddingRight, nested: true, header: f.header})
				if err != nil {
					return b, err
				}
				if len(content) == 0 {
					for _, key := range []string{"office:string-value", "office:value", "office:date-value", "office:time-value", "office:boolean-value"} {
						if value := c.Get(key); value != "" {
							r.budget -= len(value)
							if r.budget < 0 {
								return b, ErrOfficeTooLarge
							}
							content = []legacydoc.Block{{Text: value, FontSize: 12}}
							break
						}
					}
				}
			} else if ongoing[col] > 0 {
				ongoing[col]--
				cell.Top = legacydoc.ParagraphRule{}
				if ongoing[col] > 0 {
					cell.Bottom = legacydoc.ParagraphRule{}
				}
			}
			for _, paragraph := range content {
				b.Notes = append(b.Notes, paragraph.Notes...)
			}
			b.Cells = append(b.Cells, content)
			b.CellEdges = append(b.CellEdges, edges[covered])
			b.CellStyles = append(b.CellStyles, cell)
		}
	}
	return b, nil
}
