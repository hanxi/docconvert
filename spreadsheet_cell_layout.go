package docconvert

import (
	"image/color"

	"github.com/hanxi/docconvert/internal/legacyxls/biff"
	"github.com/xuri/excelize/v2"
)

type xlsxCellPrintStyle struct {
	layout biff.CellFormat
	font   *excelize.Font
	color  [3]uint8
	fill   color.NRGBA
}

func xlsxPrintFormat(book *excelize.File, cache map[int]xlsxCellPrintStyle, id int, valueType string, missing bool) (xlsxCellPrintStyle, error) {
	format, found := cache[id]
	if !found {
		style, err := book.GetStyle(id)
		if err != nil {
			return format, err
		}
		format.font = style.Font
		if style.Font != nil {
			format.layout.FontSize = style.Font.Size
			foreground := (xlsxRichRun{}).foreground(book, style.Font)
			format.color = [3]uint8{foreground.R, foreground.G, foreground.B}
		}
		// Excelize uses pattern 1 for a solid fill and resolves its theme color.
		if fill := style.Fill; fill.Type == "pattern" && fill.Pattern == 1 && len(fill.Color) > 0 {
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
