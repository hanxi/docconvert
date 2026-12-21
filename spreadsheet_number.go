package docconvert

import (
	"math"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Excel's long-date token uses regional settings. A Chinese Normal style is
// a useful locale hint when the file has no explicit LCID in the format.
func chineseSheetFont(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "宋体", "simsun", "nsimsun", "新宋体", "微软雅黑", "microsoft yahei", "黑体", "simhei", "仿宋", "fangsong", "楷体", "kaiti":
		return true
	}
	return false
}

// Keep Excelize's formatted value unless a display rule needs the original
// numeric cache. Formula expressions are never evaluated here.
func (style xlsxCellPrintStyle) displayNumber(raw string, date1904 bool) (string, bool) {
	code := style.numberCode
	if code == "" && style.numberID != 12 && style.numberID != 13 {
		return "", false
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsInf(value, 0) || math.IsNaN(value) {
		return "", false
	}
	switch {
	case style.numberID == 12 || style.numberID == 13:
		if math.Abs(value) > 0 && math.Abs(value) < 1 {
			maxDenominator := 9
			if style.numberID == 13 {
				maxDenominator = 99
			}
			return xlsxProperFraction(value, maxDenominator), true
		}
	case strings.EqualFold(code, "[DBNum1][$-804]General") && math.Abs(value) < 1e16 && math.Trunc(value) == value:
		return chineseGeneral(int64(value)), true
	case strings.HasPrefix(strings.ToUpper(code), "[$-F800]") && style.font != nil && chineseSheetFont(style.font.Family):
		if day, err := excelize.ExcelDateToTime(value, date1904); err == nil {
			return day.Format("2006年1月2日") + "　星期" + string([]rune("日一二三四五六")[day.Weekday()]), true
		}
	case value == 0 && strings.Contains(code, "*"):
		// The explicit zero section of accounting formats often consists of
		// alignment padding and a quoted dash.
		if parts := strings.Split(code, ";"); len(parts) >= 3 && strings.Contains(parts[2], `"-"`) && !strings.ContainsAny(parts[2], "0#") {
			prefix := ""
			if strings.Contains(parts[2], "$") {
				prefix = "$"
			} else if strings.Contains(parts[2], "￥") {
				prefix = "￥"
			}
			return prefix + "-", true
		}
	}
	return "", false
}

func xlsxProperFraction(value float64, maxDenominator int) string {
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	num, den, best := 0, 1, math.Inf(1)
	for d := 1; d <= maxDenominator; d++ {
		n := math.Round(value * float64(d))
		if delta := math.Abs(n/float64(d) - value); delta < best {
			num, den, best = int(n), d, delta
		}
	}
	if num == 0 {
		return "0"
	}
	if num == den {
		return sign + "1"
	}
	return sign + strconv.Itoa(num) + "/" + strconv.Itoa(den)
}

// DBNum1 groups decimal digits by ten-thousands and inserts one 零 for a
// gap, even if a whole group is empty.
func chineseGeneral(value int64) string {
	if value == 0 {
		return "零"
	}
	var out strings.Builder
	s := strconv.FormatInt(value, 10)
	if value < 0 {
		out.WriteString("负")
		s = s[1:]
	}
	digits := []rune("零一二三四五六七八九")
	unit := []string{"", "十", "百", "千"}
	groups := []string{"", "万", "亿", "兆", "京"}
	zero, started, group := false, false, false
	for i, c := range s {
		pos := len(s) - i - 1
		if c == '0' {
			zero = started
		} else {
			if zero {
				out.WriteRune('零')
				zero = false
			}
			if started || pos%4 != 1 || c != '1' {
				out.WriteRune(digits[c-'0'])
			}
			out.WriteString(unit[pos%4])
			started, group = true, true
		}
		if pos%4 == 0 && group {
			out.WriteString(groups[pos/4])
			group = false
		}
	}
	return out.String()
}
