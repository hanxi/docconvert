package docconvert

import (
	"image/color"

	"github.com/hanxi/docconvert/internal/legacyxls/biff"
	"github.com/xuri/excelize/v2"
)

type xlsxCellPrintStyle struct {
	layout     biff.CellFormat
	numberID   int
	numberCode string
	shrink     bool
	pattern    int
	vertical   string
	borders    []excelize.Border
	font       *excelize.Font
	color      [3]uint8
	fill       color.NRGBA
	background color.NRGBA
}

func xlsxPrintFormat(book *excelize.File, cache map[int]xlsxCellPrintStyle, id int, valueType string, missing bool) (xlsxCellPrintStyle, error) {
	format, found := cache[id]
	if !found {
		style, err := book.GetStyle(id)
		if err != nil {
			return format, err
		}
		format.font = style.Font
		format.numberID = style.NumFmt
		if style.CustomNumFmt != nil {
			format.numberCode = *style.CustomNumFmt
		}
		format.borders = style.Border
		if style.Font != nil {
			format.layout.FontSize = style.Font.Size
			foreground := (xlsxRichRun{}).foreground(book, style.Font)
			format.color = [3]uint8{foreground.R, foreground.G, foreground.B}
		}
		// Excelize uses pattern 1 for a solid fill and resolves its theme color.
		if fill := style.Fill; fill.Type == "pattern" && fill.Pattern >= 1 && fill.Pattern <= 18 && len(fill.Color) > 0 {
			format.pattern = fill.Pattern
			raw := fill.Color[0]
			if len(raw) == 8 {
				raw = raw[2:]
			}
			if r, g, b, ok := rgbColor(raw); ok {
				format.fill = color.NRGBA{R: r, G: g, B: b, A: 255}
			}
		}
		if alignment := style.Alignment; alignment != nil {
			format.layout.HasAlignment = true
			format.layout.Wrap = alignment.WrapText
			format.shrink = alignment.ShrinkToFit && !alignment.WrapText
			format.vertical = alignment.Vertical
			switch alignment.Horizontal {
			case "left":
				format.layout.Horizontal = biff.AlignLeft
			case "center":
				format.layout.Horizontal = biff.AlignCenter
			case "right":
				format.layout.Horizontal = biff.AlignRight
			}
		}
		cache[id] = format
	}
	if missing {
		return format, nil
	}
	switch valueType {
	case "", "n", "d":
		format.layout.Numeric = true
	case "b", "e":
		if format.layout.Horizontal == biff.AlignGeneral {
			format.layout.Horizontal = biff.AlignCenter
		}
	}
	return format, nil
}

// Excel keeps the column, row and cell alignment fixed when reducing the
// font size. Apply the same ratio to all styled spans of a rich string.
func (sheet *sheetPagination) shrinkToFit(cell *sheetPlacedCell, width, size float64) error {
	var widest float64
	if len(cell.lines) > 0 {
		if err := sheet.l.setFont(size); err != nil {
			return err
		}
		for _, line := range cell.lines {
			w, err := sheet.l.pdf.MeasureTextWidth(line)
			if err != nil {
				return err
			}
			widest = max(widest, w)
		}
	}
	for _, line := range cell.richLines {
		widest = max(widest, line.width)
	}
	if widest <= width {
		return nil
	}
	ratio := width / widest
	if len(cell.lines) > 0 {
		cell.fontSize = max(1*sheet.scale, size*ratio)
	}
	for i := range cell.richLines {
		line := &cell.richLines[i]
		line.width *= ratio
		line.size *= ratio
		for j := range line.fragments {
			f := &line.fragments[j]
			f.advance *= ratio
			f.size *= ratio
			f.rise *= ratio
		}
	}
	return nil
}
