package docconvert

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/hanxi/docconvert/internal/legacyxls"
	"github.com/hanxi/docconvert/internal/legacyxls/biff"
	"github.com/xuri/excelize/v2"
)

// Style blank cells as well as populated ones. Identical borders and
// fills share one entry, including across repeated print titles.
func (m *sheetPrintData) applyLegacyStyles(book *legacyxls.Workbook) {
	m.legacyFonts = make(map[uint16]*excelize.Font)
	indexes := make(map[biff.CellPaint]int)
	for cell, format := range m.cellFormats {
		if m.legacyFonts[format.FontID] == nil {
			m.legacyFonts[format.FontID] = book.CellFont(format.FontID)
		}
		paint := format.Paint
		if paint == (biff.CellPaint{}) {
			continue
		}
		if m.cellStyles == nil {
			m.cellStyles = make(map[int]int)
			m.styles = make(map[int]xlsxCellPrintStyle)
		}
		id, ok := indexes[paint]
		if !ok {
			id = len(indexes) + 1
			indexes[paint] = id
			var style xlsxCellPrintStyle
			if paint.Pattern != 0 {
				style.pattern = int(paint.Pattern)
				style.fill = book.IndexedColor(paint.Foreground)
				style.background = book.IndexedColor(paint.Background)
			}
			for side, b := range paint.Borders {
				if b.Style == 0 {
					continue
				}
				kind := [...]string{biff.Top: "top", biff.Left: "left", biff.Bottom: "bottom", biff.Right: "right", biff.DiagonalUp: "diagonalUp", biff.DiagonalDown: "diagonalDown"}[side]
				c := book.IndexedColor(b.Color)
				style.borders = append(style.borders, excelize.Border{Type: kind, Style: int(b.Style), Color: fmt.Sprintf("%02X%02X%02X", c.R, c.G, c.B)})
			}
			m.styles[id] = style
		}
		m.cellStyles[cell] = id
		m.cols = max(m.cols, (cell-1)%excelize.MaxColumns+1)
		m.rows = max(m.rows, (cell-1)/excelize.MaxColumns+1)
	}
}

// A merged range may store its outer borders on otherwise empty cells.
// Read the original edge styles even when a printed pane cuts the range.
func (sheet *sheetPagination) drawCellBorders(cell sheetPlacedCell, left, top, right, bottom float64) {
	if len(sheet.metadata.cellStyles) == 0 {
		return
	}
	edges := func(x, y int) []excelize.Border {
		index := x + excelize.MaxColumns*(y-1)
		return sheet.metadata.styles[sheet.metadata.cellStyles[index]].borders
	}
	r := cell.r
	primary := edges(r.left, r.top)
	for _, b := range primary {
		if b.Type == "left" && cell.leftOutside > 0 || b.Type == "right" && cell.rightOutside > 0 {
			continue
		}
		sheet.drawCellEdge(b, left, top, right, bottom)
	}
	if r.right > r.left && cell.rightOutside == 0 {
		for _, b := range edges(r.right, r.top) {
			if b.Type == "right" {
				sheet.drawCellEdge(b, left, top, right, bottom)
			}
		}
	}
	if r.bottom > r.top {
		for _, b := range edges(r.left, r.bottom) {
			if b.Type == "bottom" {
				sheet.drawCellEdge(b, left, top, right, bottom)
			}
		}
	}
}

func (sheet *sheetPagination) drawCellEdge(border excelize.Border, x0, y0, x1, y1 float64) {
	if border.Style <= 0 || x1 <= x0 || y1 <= y0 {
		return
	}
	dx, dy := 0.0, 0.0
	switch border.Type {
	case "top":
		y1 = y0
		dy = 1
	case "bottom":
		y0 = y1
		dy = -1
	case "left":
		x1 = x0
		dx = 1
	case "right":
		x0 = x1
		dx = -1
	case "diagonalUp":
		y0, y1 = y1, y0
	case "diagonalDown":
	default:
		return
	}
	width := .55
	switch border.Style {
	case 2, 8, 10, 12, 13:
		width = 1.35
	case 5:
		width = 2.25
	case 7:
		width = .25
	}
	pdf := &sheet.l.pdf
	red, green, blue, _ := rgbColor(strings.TrimPrefix(border.Color, "#"))
	pdf.SetStrokeColor(red, green, blue)
	pdf.SetLineWidth(width * sheet.scale)
	var dash []float64
	switch border.Style {
	case 3, 8:
		dash = []float64{3, 2}
	case 4:
		dash = []float64{1, 1}
	case 9, 10, 13:
		dash = []float64{4, 2, 1, 2}
	case 11, 12:
		dash = []float64{4, 2, 1, 2, 1, 2}
	}
	if len(dash) > 0 {
		for i := range dash {
			dash[i] *= sheet.scale
		}
		pdf.SetCustomLineType(dash, 0)
	}
	pdf.Line(x0, y0, x1, y1)
	if border.Style == 6 {
		inset := 1.5 * sheet.scale
		pdf.Line(x0+dx*inset, y0+dy*inset, x1+dx*inset, y1+dy*inset)
	}
	if len(dash) > 0 {
		pdf.SetLineType("solid")
	}
	pdf.SetStrokeColor(0, 0, 0)
	pdf.SetLineWidth(.25)
}

// Render Excel hatches as vectors. Dense stipples use mean coverage.
func (sheet *sheetPagination) drawCellFill(cell sheetPlacedCell, x, y, w, h float64) {
	pdf := &sheet.l.pdf
	c := cell.fill
	pattern := cell.pattern
	if w <= 0 || h <= 0 {
		return
	}
	bg := cell.background
	if bg.A == 0 {
		bg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	}
	coverage := 1.0
	switch pattern {
	case 2:
		coverage = .5
	case 3:
		coverage = .75
	case 4:
		coverage = .25
	case 17:
		coverage = .125
	case 18:
		coverage = .0625
	case 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16:
		coverage = .5
		if pattern > 10 {
			pattern -= 6
			coverage = .25
		}
		step := 3 * sheet.scale
		// Cap line generation even for a sheet of oversized merged cells.
		if step >= 1 && (w+h)*2/step+2 <= float64(maxCells-sheet.hatchLines) {
			pdf.SetFillColor(bg.R, bg.G, bg.B)
			pdf.RectFromUpperLeftWithStyle(x, y, w, h, "F")
			pdf.SetStrokeColor(c.R, c.G, c.B)
			pdf.SetLineWidth(step * coverage * .7)
			if pattern == 5 || pattern == 9 {
				for offset := step / 2; offset < h; offset += step {
					pdf.Line(x, y+offset, x+w, y+offset)
					sheet.hatchLines++
				}
			}
			if pattern == 6 || pattern == 9 {
				for offset := step / 2; offset < w; offset += step {
					pdf.Line(x+offset, y, x+offset, y+h)
					sheet.hatchLines++
				}
			}
			if pattern == 7 || pattern == 8 || pattern == 10 {
				for offset := step / 2; offset < w+h; offset += step {
					a, b := max(0, offset-h), min(w, offset)
					if pattern != 8 {
						pdf.Line(x+a, y+h-offset+a, x+b, y+h-offset+b)
						sheet.hatchLines++
					}
					if pattern != 7 {
						pdf.Line(x+a, y+offset-a, x+b, y+offset-b)
						sheet.hatchLines++
					}
				}
			}
			pdf.SetStrokeColor(0, 0, 0)
			pdf.SetLineWidth(.25)
			return
		}
	}
	blend := func(channel, background uint8) uint8 {
		return uint8(float64(channel)*coverage + float64(background)*(1-coverage) + .5)
	}
	pdf.SetFillColor(blend(c.R, bg.R), blend(c.G, bg.G), blend(c.B, bg.B))
	pdf.RectFromUpperLeftWithStyle(x, y, w, h, "F")
}
