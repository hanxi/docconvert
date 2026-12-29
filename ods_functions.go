package docconvert

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

// A lookup must keep each rectangular argument intact. Flattening into a
// single argument list loses the correspondence between a key and its row.
type odsRangeArg struct {
	cells []odsResult
	width int
}

func odsCompare(a, b odsResult) int {
	x, okX := a.number()
	y, okY := b.number()
	if okX && okY {
		return cmp.Compare(x, y)
	}
	return strings.Compare(strings.ToUpper(a.value), b.value)
}

func (e *odsExpr) rangeFunction(name string, args []odsRangeArg) (odsResult, bool) {
	fail := odsResult{}
	if len(args) == 0 {
		return fail, false
	}
	a := args[0]
	integer := func(i int, def int) int {
		if i >= len(args) {
			return def
		}
		n, ok := args[i].cells[0].number()
		if !ok || math.Abs(n) > 1e8 {
			return -2 // -1 is the valid descending MATCH mode.
		}
		return int(n)
	}
	switch name {
	case "COLUMNS":
		return odsNumber(float64(a.width))
	case "ROWS":
		return odsNumber(float64(len(a.cells) / a.width))
	case "INDEX":
		row, col := integer(1, 0), integer(2, 1)
		if row > 0 && col > 0 && row <= len(a.cells)/a.width && col <= a.width && len(args) <= 3 {
			return a.cells[(row-1)*a.width+col-1], true
		}
	case "VLOOKUP", "HLOOKUP", "MATCH":
		if len(args) < 2 || len(a.cells) != 1 {
			return fail, false
		}
		table := args[1]
		step, span, offset := table.width, table.width, 1
		mode := integer(3, 1)
		index := integer(2, 0)
		if name == "HLOOKUP" {
			step, span, offset = 1, len(table.cells)/table.width, table.width
		}
		if name == "MATCH" {
			if table.width != 1 && table.width != len(table.cells) {
				return fail, false
			}
			step, span, offset = 1, 1, 1
			mode, index = integer(2, 1), 1
		}
		if index < 1 || index > span || mode < -1 || mode > 1 {
			return fail, false
		}
		key := a.cells[0]
		key.value = strings.ToUpper(key.value)
		match := -1
		for i := range len(table.cells) / span {
			v := table.cells[i*step]
			if v.empty {
				continue
			}
			e.sheet.bookODF.work -= len(v.value) / 16
			if e.sheet.bookODF.work < 0 {
				return fail, false
			}
			delta := odsCompare(v, key)
			if delta == 0 {
				match = i
				if mode == 0 {
					break
				}
			}
			if mode != 0 && delta*mode < 0 {
				match = i
			}
		}
		if match < 0 {
			return fail, false
		}
		if name == "MATCH" {
			return odsNumber(float64(match + 1))
		}
		return table.cells[match*step+(index-1)*offset], true
	case "SUMPRODUCT":
		sum := 0.
		for i := range a.cells {
			product := 1.
			for _, arg := range args {
				if arg.width != a.width || len(arg.cells) != len(a.cells) {
					return fail, false
				}
				x, _ := arg.cells[i].number()
				product *= x
			}
			sum += product
		}
		return odsNumber(sum)
	case "COUNTIF", "SUMIF", "AVERAGEIF":
		if len(args) < 2 || len(args) > 3 || len(args[1].cells) != 1 {
			return fail, false
		}
		values := a
		if len(args) == 3 {
			values = args[2]
			if len(values.cells) != len(a.cells) || values.width != a.width {
				return fail, false
			}
		}
		criterion := args[1].cells[0]
		op := "="
		for _, prefix := range []string{"<>", ">=", "<=", ">", "<", "="} {
			if strings.HasPrefix(criterion.value, prefix) {
				op = prefix
				criterion.value = criterion.value[len(op):]
				break
			}
		}
		if strings.ContainsAny(criterion.value, "*?") {
			return fail, false
		}
		criterion.value = strings.ToUpper(criterion.value)
		_, criterion.num = odsFloat(criterion.value)
		sum, count := 0., 0
		for i, v := range a.cells {
			if criterion.num && !v.num && op != "<>" {
				continue
			}
			e.sheet.bookODF.work -= len(v.value) / 16
			if e.sheet.bookODF.work < 0 {
				return fail, false
			}
			delta := odsCompare(v, criterion)
			if !(op == "=" && delta == 0 || op == "<>" && delta != 0 || op == "<" && delta < 0 || op == ">" && delta > 0 || op == ">=" && delta >= 0 || op == "<=" && delta <= 0) {
				continue
			}
			if name == "COUNTIF" {
				sum++
				continue
			}
			if cell := values.cells[i]; cell.num {
				n, _ := cell.number()
				sum += n
				count++
			}
		}
		if name == "AVERAGEIF" {
			sum /= float64(count)
		}
		return odsNumber(sum)
	}
	return fail, false
}

func (e *odsExpr) scalarFunction(name string, args []odsResult) (odsResult, bool) {
	fail := odsResult{}
	if name == "PI" && len(args) == 0 {
		return odsNumber(math.Pi)
	}
	if len(args) == 0 {
		return fail, false
	}
	first := args[0]
	x, numeric := first.number()
	switch name {
	case "NOT", "ISNUMBER", "ISBLANK", "ISTEXT":
		result := false
		switch name {
		case "NOT":
			if !numeric {
				return fail, false
			}
			result = x == 0
		case "ISNUMBER":
			result = first.num
		case "ISBLANK":
			result = first.empty
		case "ISTEXT":
			result = !first.num && !first.empty
		}
		if result {
			return odsResult{value: "TRUE"}, true
		}
		return odsResult{value: "FALSE"}, true
	case "LOWER", "UPPER", "TRIM", "LEFT", "RIGHT", "MID":
		s := first.value
		if len(s) > 32767 {
			return fail, false
		}
		switch name {
		case "LOWER":
			s = strings.ToLower(s)
		case "UPPER":
			s = strings.ToUpper(s)
		case "TRIM":
			s = strings.Join(strings.Fields(s), " ")
		default:
			runes := []rune(s)
			pos, count := 0, 1
			if len(args) > 1 {
				v, ok := args[1].number()
				if !ok || v < 0 || v > 1e8 {
					return fail, false
				}
				count = int(v)
			}
			if name == "MID" {
				if len(args) != 3 || count < 1 {
					return fail, false
				}
				pos = min(count-1, len(runes))
				v, ok := args[2].number()
				if !ok || v < 0 || v > 1e8 {
					return fail, false
				}
				count = int(v)
			}
			count = min(count, len(runes)-pos)
			if name == "RIGHT" {
				pos = len(runes) - count
			}
			s = string(runes[pos : pos+count])
		}
		return e.join([]odsResult{{value: s}})
	case "DATE", "TIME":
		if len(args) != 3 {
			return fail, false
		}
		y, okY := args[1].number()
		z, okZ := args[2].number()
		if !numeric || !okY || !okZ || math.Abs(x) > 9999 || math.Abs(y) > 10000 || math.Abs(z) > 1000000 {
			return fail, false
		}
		if name == "TIME" {
			sec := int(x)*3600 + int(y)*60 + int(z)
			if sec < 0 {
				return fail, false
			}
			return odsNumber(float64(sec%86400) / 86400)
		}
		if x < 100 {
			return fail, false
		}
		d := time.Date(int(x), time.Month(y), int(z), 0, 0, 0, 0, time.UTC)
		return odsNumber(float64(d.Unix()-odsEpoch(e.sheet.bookODF).Unix()) / 86400)
	case "DAY", "MONTH", "YEAR", "HOUR", "MINUTE", "SECOND":
		if !numeric || math.Abs(x) > 4000000 {
			return fail, false
		}
		t := time.Unix(odsEpoch(e.sheet.bookODF).Unix()+int64(math.Round(x*86400)), 0).UTC()
		parts := map[string]int{"DAY": t.Day(), "MONTH": int(t.Month()), "YEAR": t.Year(), "HOUR": t.Hour(), "MINUTE": t.Minute(), "SECOND": t.Second()}
		return odsNumber(float64(parts[name]))
	case "MEDIAN", "SUMSQ", "VAR", "VARP", "STDEV", "STDEVP", "COUNTBLANK":
		var vals []float64
		mean, m2, sumSq := 0., 0., 0.
		blanks := 0
		for _, arg := range args {
			if arg.empty || arg.value == "" {
				blanks++
			}
			if !arg.num {
				continue
			}
			n, _ := arg.number()
			vals = append(vals, n)
			delta := n - mean
			mean += delta / float64(len(vals))
			m2 += delta * (n - mean)
			sumSq += n * n
		}
		if name == "COUNTBLANK" {
			return odsNumber(float64(blanks))
		}
		if name == "SUMSQ" {
			return odsNumber(sumSq)
		}
		size := len(vals)
		if size == 0 {
			return fail, false
		}
		if name == "MEDIAN" {
			slices.Sort(vals)
			return odsNumber((vals[(size-1)/2] + vals[size/2]) / 2)
		}
		if name == "VAR" || name == "STDEV" {
			size--
		}
		v := m2 / float64(size)
		if strings.HasPrefix(name, "STDEV") {
			v = math.Sqrt(v)
		}
		return odsNumber(v)
	}
	if !numeric {
		return fail, false
	}
	if len(args) == 1 {
		switch name {
		case "EXP":
			return odsNumber(math.Exp(x))
		case "LN":
			return odsNumber(math.Log(x))
		case "LOG10":
			return odsNumber(math.Log10(x))
		case "SIN":
			return odsNumber(math.Sin(x))
		case "COS":
			return odsNumber(math.Cos(x))
		case "TAN":
			return odsNumber(math.Tan(x))
		case "ASIN":
			return odsNumber(math.Asin(x))
		case "ACOS":
			return odsNumber(math.Acos(x))
		case "ATAN":
			return odsNumber(math.Atan(x))
		case "DEGREES":
			return odsNumber(x * 180 / math.Pi)
		case "RADIANS":
			return odsNumber(x * math.Pi / 180)
		}
	}
	if len(args) <= 2 {
		y := 0.
		if len(args) == 2 {
			n, ok := args[1].number()
			if !ok {
				return fail, false
			}
			y = n
		}
		if name == "LOG" {
			if len(args) == 1 {
				y = 10
			}
			return odsNumber(math.Log(x) / math.Log(y))
		}
		if math.Abs(y) > 200 {
			return fail, false
		}
		m := math.Pow10(int(y))
		switch name {
		case "ROUNDUP":
			return odsNumber(math.Copysign(math.Ceil(math.Abs(x)*m)/m, x))
		case "ROUNDDOWN", "TRUNC":
			return odsNumber(math.Trunc(x*m) / m)
		}
	}
	return fail, false
}
