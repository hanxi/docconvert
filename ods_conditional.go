package docconvert

import (
	"image/color"
	"math"
	"strings"

	"github.com/hanxi/docconvert/internal/odf"
)

// Calc stores conditional formatting in calcext. Rules share the same
// workbook budget as formulas, including rules over mostly empty ranges.
func (s *odsSheet) conditionalFormats() error {
	group := s.table.Child("calcext:conditional-formats")
	for _, rule := range group.All("calcext:conditional-format") {
		values := map[int]float64{}
		low, high := math.Inf(1), math.Inf(-1)
		for _, ref := range odsRanges(rule.Get("calcext:target-range-address")) {
			sheet, r, ok := odsRef(ref)
			if !ok || sheet != "" && sheet != s.name {
				continue
			}
			r.bottom = min(r.bottom, s.metadata.rows)
			r.right = min(r.right, s.metadata.cols)
			if r.top > r.bottom || r.left > r.right {
				continue
			}
			if r.right-r.left+1 > s.bookODF.work/(r.bottom-r.top+1) {
				return ErrOfficeTooLarge
			}
			s.bookODF.work -= (r.bottom - r.top + 1) * (r.right - r.left + 1)
			for row := r.top; row <= r.bottom; row++ {
				if err := s.l.ctx.Err(); err != nil {
					return err
				}
				for col := r.left; col <= r.right; col++ {
					i := odsIndex(col, row)
					c := s.cells[i]
					if c == nil {
						continue
					}
					if c.formula != "" {
						s.calculate(c, 0)
					}
					if v, ok := odsFloat(c.raw); c.numeric && ok {
						values[i] = v
						low, high = min(low, v), max(high, v)
					}
				}
			}
		}
		if len(values) == 0 {
			continue
		}
		for _, entry := range rule.Children {
			s.bookODF.work -= len(values)
			if s.bookODF.work < 0 {
				return ErrOfficeTooLarge
			}
			switch entry.Name {
			case "calcext:condition":
				style := entry.Get("calcext:apply-style-name")
				cond := entry.Get("calcext:value")
				for i, v := range values {
					if len(cond) <= 256 && odsCondition(cond, v) {
						s.cells[i].style = style
					}
				}
			case "calcext:data-bar":
				limits := entry.All("calcext:formatting-entry")
				if len(limits) != 2 {
					continue
				}
				start, a := s.limit(limits[0], low, high)
				end, b := s.limit(limits[1], low, high)
				if !a || !b || start >= end || math.IsInf(end-start, 0) {
					continue
				}
				positive, negative := odsColor(entry.Get("calcext:positive-color")), odsColor(entry.Get("calcext:negative-color"))
				if positive.A == 0 {
					positive = color.NRGBA{R: 99, G: 142, B: 198, A: 255}
				}
				if negative.A == 0 {
					negative = positive
				}
				if s.metadata.dataBars == nil {
					s.metadata.dataBars = map[int]sheetDataBar{}
				}
				unit := func(v float64) float64 { return min(1, max(0, (v-start)/(end-start))) }
				for i, v := range values {
					c := positive
					if v < 0 {
						c = negative
					}
					s.metadata.dataBars[i] = sheetDataBar{from: min(unit(0), unit(v)), to: max(unit(0), unit(v)), color: [3]uint8{c.R, c.G, c.B}, hideValue: entry.Get("calcext:show-value") == "false"}
				}
			case "calcext:color-scale":
				entries := entry.All("calcext:color-scale-entry")
				if len(entries) < 2 || len(entries) > 3 {
					continue
				}
				for j := 1; j < len(entries); j++ {
					p, q := entries[j-1], entries[j]
					lo, a := s.limit(p, low, high)
					hi, b := s.limit(q, low, high)
					if !a || !b || lo >= hi || math.IsInf(hi-lo, 0) {
						continue
					}
					start, end := odsColor(p.Get("calcext:color")), odsColor(q.Get("calcext:color"))
					for i, v := range values {
						if v < lo && j > 1 || v > hi && j < len(entries)-1 {
							continue
						}
						t := min(1, max(0, (v-lo)/(hi-lo)))
						mix := func(a, b uint8) uint8 { return uint8(math.Round((1-t)*float64(a) + t*float64(b))) }
						s.metadata.cellFills[i] = color.NRGBA{R: mix(start.R, end.R), G: mix(start.G, end.G), B: mix(start.B, end.B), A: 255}
					}
				}
			}
		}
	}
	return nil
}

func (s *odsSheet) limit(entry *odf.Node, low, high float64) (float64, bool) {
	raw := entry.Get("calcext:value")
	switch entry.Get("calcext:type") {
	case "minimum", "min":
		return low, true
	case "maximum", "max":
		return high, true
	case "percent":
		v, ok := odsFloat(raw)
		return low + (high-low)*v/100, ok
	case "formula":
		e := odsExpr{sheet: s, input: strings.TrimPrefix(raw, "=")}
		if v, ok := e.expr(0); ok && e.input == "" {
			return v.number()
		}
		return 0, false
	}
	return odsFloat(raw)
}

func odsCondition(cond string, value float64) bool {
	cond = strings.TrimSpace(strings.TrimPrefix(cond, "cell-content()"))
	for _, op := range []string{"<=", ">=", "!=", "<>", "=", "<", ">"} {
		if raw, ok := strings.CutPrefix(cond, op); ok {
			n, ok := odsFloat(raw)
			if !ok {
				return false
			}
			switch op {
			case "<=":
				return value <= n
			case ">=":
				return value >= n
			case "!=", "<>":
				return value != n
			case "=":
				return value == n
			case "<":
				return value < n
			case ">":
				return value > n
			}
		}
	}
	if raw, ok := strings.CutPrefix(cond, "between("); ok {
		left, right, _ := strings.Cut(strings.TrimSuffix(raw, ")"), ",")
		l, a := odsFloat(left)
		r, b := odsFloat(right)
		return a && b && value >= min(l, r) && value <= max(l, r)
	}
	return false
}
