package docconvert

import "testing"

func TestOpenFormulaFunctions(t *testing.T) {
	b := &odsBook{expressions: map[string]string{"COST": "of:=2+3"}, work: 100000, text: 100000}
	s := &odsSheet{sheetPagination: sheetPagination{l: &layout{ctx: t.Context()}}, bookODF: b, cells: map[int]*odsCell{}}
	for y, row := range [][]string{{"1", "10"}, {"2", "20"}, {"3", "30"}} {
		for x, n := range row {
			s.cells[odsIndex(x+1, y+1)] = &odsCell{raw: n, numeric: true}
		}
	}
	for expression, want := range map[string]string{
		"IF(FALSE();1/0;COST)": "5", `IF(TRUE();IF(2>1;"a;()";0);1/0)`: "a;()",
		"INDEX([.A1:.B3];2;2)": "20", "MATCH(2;[.A1:.A3];0)": "2",
		"VLOOKUP(2;[.A1:.B3];2;FALSE())": "20", "HLOOKUP(10;[.A1:.B3];3;0)": "30",
		"SUMPRODUCT([.A1:.A3];[.B1:.B3])":  "140",
		`SUMIF([.A1:.A3];">=2";[.B1:.B3])`: "50", `COUNTIF([.A1:.A3];"<>2")`: "2",
		`AVERAGEIF([.A1:.A3];">1";[.B1:.B3])`: "25",
		"COUNTBLANK([.A1:.A5])":               "2", "MEDIAN([.A1:.B3])": "6.5", "STDEV([.A1:.A3])": "1",
		"SUMSQ([.A1:.A3])": "14", "VAR([.B1:.B3])": "100", "COLUMNS([.A1:.B3])": "2",
		"YEAR(DATE(2024;2;29))": "2024", "DAY(DATE(2024;3;1)-1)": "29",
		"HOUR(TIME(20;45;3))": "20", "MINUTE(TIME(20;45;3))": "45",
		"ROUNDUP(-1.214;2)": "-1.22", "ROUNDDOWN(-1.214;2)": "-1.21",
		"LOG(8;2)": "3", "SIN(RADIANS(90))": "1",
		`MID("春夏秋冬";2;2)`: "夏秋", `UPPER(TRIM(" go  test "))`: "GO TEST",
		"INDEX([.A1:.B3];4;2)": "", "VLOOKUP(9;[.A1:.B3];2;0)": "", "SUMPRODUCT([.A1:.B3];[.A1:.A3])": "",
	} {
		t.Run(expression, func(t *testing.T) {
			expr := odsExpr{sheet: s, input: expression}
			v, ok := expr.expr(0)
			if ok != (want != "") || v.value != want || ok && expr.input != "" {
				t.Errorf("got %q (%v), rest %q, want %q", v.value, ok, expr.input, want)
			}
		})
	}
}
