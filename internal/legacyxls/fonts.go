package legacyxls

import (
	"context"
	"fmt"
	"slices"

	"github.com/hanxi/docconvert/internal/legacyxls/biff"
	"github.com/xuri/excelize/v2"
)

// Both the renderer and the browser preflight read the same FONT records.
func readFont(rec record, early, biff8 bool) drawingFont {
	var f drawingFont
	data := rec.data
	if len(data) >= 2 {
		height := le.Uint16(data)
		if height >= 20 && height <= 8180 {
			f.size = float64(height) / 20
		}
	}
	if len(data) >= 4 {
		flags := le.Uint16(data[2:])
		f.bold, f.italic = flags&1 != 0, flags&2 != 0
		f.underline, f.strike = flags&4 != 0, flags&8 != 0
	}
	name := 14
	if early {
		name = 6
		if rec.code == 0x0031 { // BIFF2 has no inline color index.
			name = 4
		}
	} else if len(data) >= 8 && le.Uint16(data[6:]) != 0 {
		f.bold = le.Uint16(data[6:]) >= 600
	}
	if !early && len(data) > 10 {
		f.underline = data[10] != 0
	}
	if name >= 6 && len(data) >= 6 {
		f.color = le.Uint16(data[4:])
	}
	if len(data) > name {
		f.name = standardFontName(data[name:], biff8)
		f.digitAdvance = standardFontDigitAdvance(f.name)
	}
	return f
}

// CellFont resolves the saved BIFF index, including the unused index 4.
func (w *Workbook) CellFont(id uint16) *excelize.Font {
	f, _ := drawingFontForID(w.fonts, id)
	if f.name == "" {
		f.name = w.NormalFontName
	}
	result := &excelize.Font{Family: f.name, Size: f.size, Bold: f.bold, Italic: f.italic, Strike: f.strike}
	if f.underline {
		result.Underline = "single"
	}
	if rgb, ok := drawingTextColor(f.color, w.palette); ok && rgb != 0 && !(w.EarlyBIFF && f.color == 24) {
		result.Color = fmt.Sprintf("%02X%02X%02X", uint8(rgb), uint8(rgb>>8), uint8(rgb>>16))
	}
	return result
}

// FontNames reads just the font table. The main parser validates the
// workbook when converting, including any unsupported BIFF versions.
func FontNames(data []byte) []string {
	early, err := biff.ReadOld(context.Background(), data, nil)
	if err != nil {
		return nil
	}
	if !early {
		data, err = compoundWorkbook(data)
		if err != nil {
			return nil
		}
	}
	pos := 0
	first, err := nextRecord(data, &pos)
	if err != nil || len(first.data) < 4 {
		return nil
	}
	biff8 := !early && le.Uint16(first.data) == 0x0600
	var result []string
	for fonts := 0; pos < len(data) && fonts < 1022; {
		r, err := nextRecord(data, &pos)
		if err != nil || r.code == 0x000a || r.code == 0x002f {
			break
		}
		if r.code == 0x0031 || early && r.code == 0x0231 {
			fonts++
			name := readFont(r, early, biff8).name
			if name != "" && !slices.Contains(result, name) {
				result = append(result, name)
			}
		}
	}
	return result
}
