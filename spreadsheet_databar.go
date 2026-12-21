package docconvert

import (
	"math"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

type sheetDataBar struct {
	from, to  float64
	color     [3]uint8
	hideValue bool
}

type sheetConditionalFormatting struct {
	Reference string `xml:"sqref,attr"`
	Rules     []struct {
		Type string `xml:"type,attr"`
		Bar  *struct {
			ShowValue *bool           `xml:"showValue,attr"`
			Limits    []sheetBarLimit `xml:"cfvo"`
			Color     struct {
				RGB     string  `xml:"rgb,attr"`
				Theme   *int    `xml:"theme,attr"`
				Tint    float64 `xml:"tint,attr"`
				Indexed int     `xml:"indexed,attr"`
			} `xml:"color"`
		} `xml:"dataBar"`
	} `xml:"cfRule"`
}

type sheetBarLimit struct {
	Type  string `xml:"type,attr"`
	Value string `xml:"val,attr"`
}

type sheetBarValues struct {
	numbers map[int]float64
	names   map[string]float64
	formats []sheetConditionalFormatting
}

// Conditional formatting can refer to a defined name. Reuse a matching
// cached formula result, never evaluate formula text or load linked books.
func (v *sheetBarValues) record(index int, raw string, formula *string) {
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return
	}
	if v.numbers == nil {
		v.numbers = make(map[int]float64)
	}
	v.numbers[index] = n
	if formula != nil && *formula != "" && len(*formula) <= 255 && !strings.ContainsAny(*formula, "[]()!:,+*/") {
		if v.names == nil {
			v.names = make(map[string]float64)
		}
		v.names[strings.ToLower(*formula)] = n
	}
}

func (v *sheetBarValues) resolve(limit sheetBarLimit, low, high float64) (float64, bool) {
	switch limit.Type {
	case "min":
		return low, true
	case "max":
		return high, true
	case "num", "formula":
		value := strings.TrimPrefix(strings.TrimSpace(limit.Value), "=")
		if number, err := strconv.ParseFloat(value, 64); err == nil {
			return number, !math.IsNaN(number) && !math.IsInf(number, 0)
		}
		if x, y, err := excelize.CellNameToCoordinates(strings.ReplaceAll(value, "$", "")); err == nil {
			n, ok := v.numbers[x+(y-1)*excelize.MaxColumns]
			return n, ok
		}
		n, ok := v.names[strings.ToLower(value)]
		return n, ok
	}
	return 0, false
}

// Keep the regular SpreadsheetML rule even if a newer extension repeats
// its formatting. Unresolvable conditions must not hide the printed number.
func (v *sheetBarValues) bars(book *excelize.File) map[int]sheetDataBar {
	if len(v.formats) == 0 {
		return nil
	}
	result := make(map[int]sheetDataBar)
	budget := int64(maxCells)
	for _, format := range v.formats {
		for _, rule := range format.Rules {
			bar := rule.Bar
			if rule.Type != "dataBar" || bar == nil || len(bar.Limits) != 2 {
				continue
			}
			var indexes []int
			low, high := math.Inf(1), math.Inf(-1)
			for _, ref := range strings.Fields(format.Reference) {
				area, err := readRange(ref)
				if err != nil {
					continue
				}
				budget -= int64(area.right-area.left+1) * int64(area.bottom-area.top+1)
				if budget < 0 {
					return result
				}
				for row := area.top; row <= area.bottom; row++ {
					for col := area.left; col <= area.right; col++ {
						index := col + excelize.MaxColumns*(row-1)
						if n, ok := v.numbers[index]; ok {
							indexes = append(indexes, index)
							low, high = min(low, n), max(high, n)
						}
					}
				}
			}
			lower, ok1 := v.resolve(bar.Limits[0], low, high)
			upper, ok2 := v.resolve(bar.Limits[1], low, high)
			if !ok1 || !ok2 || !(upper > lower) || math.IsInf(upper-lower, 0) {
				continue
			}
			c := bar.Color
			color := (xlsxRichRun{}).foreground(book, &excelize.Font{Color: c.RGB, ColorTheme: c.Theme, ColorTint: c.Tint, ColorIndexed: c.Indexed})
			unit := func(n float64) float64 { return max(0, min(1, (n-lower)/(upper-lower))) }
			zero := unit(0)
			for _, index := range indexes {
				if _, found := result[index]; found {
					continue
				}
				value := unit(v.numbers[index])
				result[index] = sheetDataBar{from: min(zero, value), to: max(zero, value), color: [3]uint8{color.R, color.G, color.B}, hideValue: bar.ShowValue != nil && !*bar.ShowValue}
			}
		}
	}
	return result
}
