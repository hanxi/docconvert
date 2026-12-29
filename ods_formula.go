package docconvert

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Evaluate local, deterministic OpenFormula expressions only. A workbook-wide
// operation budget is shared across references, ranges and all worksheets.
// Never hand formula text from an upload to a shell or resolve external links.
type odsExpr struct {
	sheet *odsSheet
	input string
	depth int
}

type odsResult struct {
	value string
	num   bool
	empty bool
}

func odsNumber(n float64) (odsResult, bool) {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return odsResult{}, false
	}
	return odsResult{value: strconv.FormatFloat(n, 'g', 15, 64), num: true}, true
}

func (r odsResult) number() (float64, bool) {
	switch {
	case r.empty || r.value == "FALSE":
		return 0, true
	case r.value == "TRUE":
		return 1, true
	case r.num:
		return odsFloat(r.value)
	}
	return 0, false
}

func (s *odsSheet) calculate(c *odsCell, depth int) (odsResult, bool) {
	if c == nil || c.raw == "" && c.formula == "" && c.text == "" {
		return odsResult{empty: true}, true
	}
	if c.busy || depth > 64 {
		return odsResult{}, false
	}
	if !c.done && c.formula != "" {
		c.busy = true
		text := odsExpression(c.formula)
		e := odsExpr{s, text, depth}
		r, ok := e.expr(0)
		if ok && strings.TrimSpace(e.input) == "" {
			if r.empty {
				r = odsResult{value: "0", num: true}
			}
			// Reuse a formatted cache only if it represents the same value.
			same := r.value == c.raw
			if c.numeric && r.num {
				prev, a := odsFloat(c.raw)
				next, b := r.number()
				same = a && b && prev == next
			}
			if !same {
				c.text = ""
			}
			c.raw, c.numeric = r.value, r.num
		} else if c.text == "" && c.raw == "" {
			c.text = "=" + text
			s.l.warnings[OfficeMissingFormulaResult] = true
		} else {
			// A producer-supplied cache may predate changes to dependent cells.
			s.l.warnings[OfficeLayoutChanged] = true
		}
		c.busy = false
		c.done = true
	}
	return odsResult{value: c.raw, num: c.numeric}, c.raw != "" || c.formula == ""
}

func (e *odsExpr) take(prefix string) bool {
	e.input = strings.TrimSpace(e.input)
	rest, ok := strings.CutPrefix(e.input, prefix)
	if ok {
		e.input = rest
	}
	return ok
}

func (e *odsExpr) expr(minPrec int) (odsResult, bool) {
	b := e.sheet.bookODF
	b.work--
	if b.work < 0 || e.depth > 64 || e.sheet.l.ctx.Err() != nil {
		return odsResult{}, false
	}
	e.depth++
	defer func() { e.depth-- }()
	left, ok := e.atom()
	if !ok {
		return odsResult{}, false
	}
	for {
		if e.take("%") {
			n, ok := left.number()
			if !ok {
				return odsResult{}, false
			}
			left, _ = odsNumber(n / 100)
			continue
		}
		op, prec := "", 0
		for _, pair := range []struct {
			op   string
			prec int
		}{{"<=", 1}, {">=", 1}, {"<>", 1}, {"=", 1}, {"<", 1}, {">", 1}, {"&", 2}, {"+", 3}, {"-", 3}, {"*", 4}, {"/", 4}, {"^", 5}} {
			if pair.prec >= minPrec && e.take(pair.op) {
				op, prec = pair.op, pair.prec
				break
			}
		}
		if op == "" {
			return left, true
		}
		right, ok := e.expr(prec + 1)
		if !ok {
			return odsResult{}, false
		}
		if op == "&" {
			left, ok = e.join([]odsResult{left, right})
			if !ok {
				return odsResult{}, false
			}
			continue
		}
		a, an := left.number()
		c, cn := right.number()
		if prec == 1 {
			cmp := strings.Compare(left.value, right.value)
			if an && cn {
				cmp = 0
				if a < c {
					cmp = -1
				} else if a > c {
					cmp = 1
				}
			}
			cond := map[string]bool{"=": cmp == 0, "<>": cmp != 0, "<": cmp < 0, ">": cmp > 0, "<=": cmp <= 0, ">=": cmp >= 0}
			left = odsResult{value: strings.ToUpper(strconv.FormatBool(cond[op]))}
			continue
		}
		if !an || !cn {
			return odsResult{}, false
		}
		switch op {
		case "+":
			a += c
		case "-":
			a -= c
		case "*":
			a *= c
		case "/":
			a /= c
		case "^":
			a = math.Pow(a, c)
		}
		left, ok = odsNumber(a)
		if !ok {
			return odsResult{}, false
		}
	}
}

func (e *odsExpr) atom() (odsResult, bool) {
	switch {
	case e.take("("):
		v, ok := e.expr(0)
		return v, ok && e.take(")")
	case e.take("+"):
		return e.expr(6)
	case e.take("-"):
		r, ok := e.expr(6)
		n, numeric := r.number()
		if !ok || !numeric {
			return odsResult{}, false
		}
		return odsNumber(-n)
	case e.take("\""):
		var str strings.Builder
		for {
			v, rest, ok := strings.Cut(e.input, "\"")
			if !ok {
				return odsResult{}, false
			}
			e.input = rest
			str.WriteString(v)
			if !strings.HasPrefix(rest, "\"") {
				return odsResult{value: str.String()}, true
			}
			e.input = e.input[1:]
			str.WriteByte('"')
		}
	case strings.HasPrefix(e.input, "["):
		values, ok := e.reference()
		if ok && len(values) == 1 {
			return values[0], true
		}
		return odsResult{}, false
	}
	if e.input == "" {
		return odsResult{}, false
	}
	if e.input[0] >= '0' && e.input[0] <= '9' || e.input[0] == '.' {
		end := 0
		for end < len(e.input) && strings.ContainsRune("0123456789.", rune(e.input[end])) {
			end++
		}
		if end < len(e.input) && (e.input[end] == 'E' || e.input[end] == 'e') {
			end++
			if end < len(e.input) && (e.input[end] == '-' || e.input[end] == '+') {
				end++
			}
			for end < len(e.input) && e.input[end] >= '0' && e.input[end] <= '9' {
				end++
			}
		}
		n, ok := odsFloat(e.input[:end])
		if !ok {
			return odsResult{}, false
		}
		e.input = e.input[end:]
		return odsNumber(n)
	}
	end := 0
	for end < len(e.input) {
		ch := e.input[end]
		if !(ch == '_' || ch == '.' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch >= 128) {
			break
		}
		end++
	}
	if end == 0 {
		return odsResult{}, false
	}
	name := strings.ToUpper(e.input[:end])
	e.input = e.input[end:]
	if !e.take("(") {
		if name == "TRUE" || name == "FALSE" {
			return odsResult{value: name}, true
		}
		if raw := e.sheet.bookODF.expressions[name]; raw != "" {
			e.sheet.bookODF.work -= len(raw)
			nested := odsExpr{sheet: e.sheet, input: odsExpression(raw), depth: e.depth + 1}
			v, ok := nested.expr(0)
			return v, ok && strings.TrimSpace(nested.input) == ""
		}
		if ref := e.sheet.bookODF.names[name]; ref != "" {
			values, ok := e.rangeValues(ref)
			if ok && len(values) == 1 {
				return values[0], true
			}
		}
		return odsResult{}, false
	}
	if name == "IF" {
		return e.conditional()
	}
	var args []odsResult
	var ranges []odsRangeArg
	keepShape := false
	switch name {
	case "SUMIF", "COUNTIF", "AVERAGEIF", "VLOOKUP", "HLOOKUP", "INDEX", "MATCH", "ROWS", "COLUMNS", "SUMPRODUCT":
		keepShape = true
	}
	if !e.take(")") {
		for {
			if len(args) > maxCells || len(ranges) > 256 {
				return odsResult{}, false
			}
			e.input = strings.TrimSpace(e.input)
			var ref string
			if strings.HasPrefix(e.input, "[") {
				part, rest, ok := strings.Cut(e.input[1:], "]")
				if ok && strings.Contains(part, ":") {
					ref = part
					e.input = rest
				}
			} else if len(e.sheet.bookODF.names) > 0 {
				end := strings.IndexAny(e.input, ";)")
				if end >= 0 && end <= 256 {
					ref = e.sheet.bookODF.names[strings.ToUpper(strings.TrimSpace(e.input[:end]))]
					if ref != "" {
						e.input = e.input[end:]
					}
				}
			}
			if ref != "" {
				if !keepShape {
					switch name {
					case "SUM", "PRODUCT", "MIN", "MAX", "COUNT", "COUNTA", "AVERAGE", "CONCAT", "CONCATENATE", "AND", "OR", "MEDIAN", "SUMSQ", "STDEV", "STDEVP", "VAR", "VARP", "COUNTBLANK":
					default:
						return odsResult{}, false
					}
				}
				values, ok := e.rangeValues(ref)
				if !ok {
					return odsResult{}, false
				}
				if keepShape {
					_, area, _ := odsRef(ref)
					ranges = append(ranges, odsRangeArg{values, area.right - area.left + 1})
				} else {
					args = append(args, values...)
				}
			} else {
				v, ok := e.expr(0)
				if !ok {
					return odsResult{}, false
				}
				if keepShape {
					ranges = append(ranges, odsRangeArg{[]odsResult{v}, 1})
				} else {
					args = append(args, v)
				}
			}
			if e.take(")") {
				break
			}
			if !e.take(";") {
				return odsResult{}, false
			}
		}
	}
	if keepShape {
		return e.rangeFunction(name, ranges)
	}
	return e.call(name, args)
}

func (e *odsExpr) reference() ([]odsResult, bool) {
	ref, rest, ok := strings.Cut(e.input[1:], "]")
	if !ok {
		return nil, false
	}
	e.input = rest
	return e.rangeValues(ref)
}

func (e *odsExpr) rangeValues(ref string) ([]odsResult, bool) {
	name, r, ok := odsRef(ref)
	if !ok {
		return nil, false
	}
	s := e.sheet
	if name != "" {
		s = s.bookODF.sheets[name]
	}
	if s == nil {
		return nil, false
	}
	width, height := r.right-r.left+1, r.bottom-r.top+1
	if r.bottom > maxODSRows || width > maxCells/height {
		return nil, false
	}
	s.bookODF.work -= width * height
	if s.bookODF.work < 0 {
		return nil, false
	}
	v := make([]odsResult, 0, width*height)
	for y := r.top; y <= r.bottom; y++ {
		for x := r.left; x <= r.right; x++ {
			c, ok := s.calculate(s.cells[odsIndex(x, y)], e.depth+1)
			if !ok {
				return nil, false
			}
			v = append(v, c)
		}
	}
	return v, true
}

func (e *odsExpr) join(args []odsResult) (odsResult, bool) {
	var b strings.Builder
	for _, r := range args {
		if len(r.value) > 32767-b.Len() {
			return odsResult{}, false
		}
		e.sheet.bookODF.text -= len(r.value)
		if e.sheet.bookODF.text < 0 {
			return odsResult{}, false
		}
		b.WriteString(r.value)
	}
	return odsResult{value: b.String()}, true
}

func (e *odsExpr) call(name string, args []odsResult) (odsResult, bool) {
	switch name {
	case "TRUE", "FALSE":
		return odsResult{value: name}, len(args) == 0
	case "CONCATENATE", "CONCAT":
		return e.join(args)
	case "LEN":
		if len(args) == 1 {
			return odsNumber(float64(utf8.RuneCountInString(args[0].value)))
		}
	case "ABS", "ROUND", "INT", "SQRT", "SIGN", "POWER", "MOD":
		if len(args) < 1 || len(args) > 2 {
			return odsResult{}, false
		}
		n, ok := args[0].number()
		if !ok {
			return odsResult{}, false
		}
		var y float64
		if len(args) == 2 {
			y, ok = args[1].number()
			if !ok {
				return odsResult{}, false
			}
		}
		switch name {
		case "ABS":
			return odsNumber(math.Abs(n))
		case "SIGN":
			if n == 0 {
				return odsNumber(0)
			}
			return odsNumber(math.Copysign(1, n))
		case "SQRT":
			return odsNumber(math.Sqrt(n))
		case "INT":
			return odsNumber(math.Floor(n))
		case "POWER":
			if len(args) == 2 {
				return odsNumber(math.Pow(n, y))
			}
		case "MOD":
			return odsNumber(n - y*math.Floor(n/y))
		case "ROUND":
			if math.Abs(y) > 200 {
				return odsResult{}, false
			}
			m := math.Pow10(int(y))
			return odsNumber(math.Round(n*m) / m)
		}
	case "SUM", "PRODUCT", "MIN", "MAX", "COUNT", "COUNTA", "AVERAGE", "AND", "OR":
		var sum, count, nonempty float64
		product, lo, hi := 1., math.Inf(1), math.Inf(-1)
		and, or := true, false
		for _, v := range args {
			if v.empty {
				continue
			}
			nonempty++
			n, ok := v.number()
			if !ok {
				continue
			}
			and = and && n != 0
			or = or || n != 0
			if !v.num {
				continue
			}
			count++
			sum += n
			product *= n
			lo, hi = min(lo, n), max(hi, n)
		}
		switch name {
		case "AND", "OR":
			return odsResult{value: strings.ToUpper(strconv.FormatBool(name == "AND" && and || name == "OR" && or))}, true
		case "SUM":
			return odsNumber(sum)
		case "MAX":
			return odsNumber(hi)
		case "MIN":
			return odsNumber(lo)
		case "PRODUCT":
			return odsNumber(product)
		case "COUNT":
			return odsNumber(count)
		case "COUNTA":
			return odsNumber(nonempty)
		case "AVERAGE":
			return odsNumber(sum / count)
		}
	}
	return e.scalarFunction(name, args)
}

func odsExpression(s string) string {
	s = strings.TrimSpace(s)
	if prefix, body, ok := strings.Cut(s, ":="); ok && !strings.ContainsAny(prefix, "=()[]\"") {
		return body
	}
	return strings.TrimPrefix(s, "=")
}

// IF evaluates just the selected branch. A reference cycle, error, or an
// unsupported expression in the unused branch must not change the result.
func (e *odsExpr) conditional() (odsResult, bool) {
	condition, ok := e.expr(0)
	v, numeric := condition.number()
	if !ok || !numeric || !e.take(";") {
		return odsResult{}, false
	}
	depth, split := 0, -1
	var quote byte
	for i := 0; i < len(e.input); i++ {
		ch := e.input[i]
		if quote != 0 {
			if ch == quote {
				if i+1 < len(e.input) && e.input[i+1] == quote {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', 39:
			quote = ch
		case '(':
			depth++
		case ';':
			if depth == 0 {
				if split >= 0 {
					return odsResult{}, false
				}
				split = i
			}
		case ')':
			if depth > 0 {
				depth--
				continue
			}
			body := e.input[:i]
			e.input = e.input[i+1:]
			if split < 0 {
				if v == 0 {
					return odsResult{value: "FALSE"}, true
				}
			} else if v != 0 {
				body = body[:split]
			} else {
				body = body[split+1:]
			}
			nested := odsExpr{e.sheet, body, e.depth + 1}
			value, valid := nested.expr(0)
			return value, valid && strings.TrimSpace(nested.input) == ""
		}
	}
	return odsResult{}, false
}
