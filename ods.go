package docconvert

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hanxi/docconvert/internal/legacyxls"
	"github.com/hanxi/docconvert/internal/legacyxls/biff"
	"github.com/hanxi/docconvert/internal/odf"
	"github.com/xuri/excelize/v2"
)

// Keep the sheet model sparse until the page planner has a bounded print
// rectangle. Calc commonly writes trailing repeats all the way to row 1048576.
type odsBook struct {
	*odf.Document
	art         *odpDeck
	sheets      map[string]*odsSheet
	names       map[string]string
	expressions map[string]string
	epoch       time.Time

	remaining, work, text int
}

type odsSheet struct {
	sheetPagination
	bookODF  *odsBook
	table    *odf.Node
	options  sheetPrintOptions
	cells    map[int]*odsCell
	order    []int
	columns  []string
	styleIDs map[string]int
	draws    []odsDrawing

	rowSpans []odsRowSpan
	row      int
}

type odsCell struct {
	text, raw, formula  string
	numeric, busy, done bool
	style               string
	node                *odf.Node
}

func (l *layout) renderODS(d *odf.Document) error {
	b := &odsBook{Document: d, sheets: map[string]*odsSheet{}, names: map[string]string{}, expressions: map[string]string{}, remaining: maxCells, work: 8 * maxCells, text: maxText}
	b.epoch = odsEpoch(b)
	for _, r := range d.Body.All("table:named-range") {
		b.names[strings.ToUpper(r.Get("table:name"))] = r.Get("table:cell-range-address")
	}
	for _, r := range d.Body.All("table:named-expression") {
		b.expressions[strings.ToUpper(r.Get("table:name"))] = r.Get("table:expression")
	}
	var visible []*odsSheet
	for _, table := range d.Body.Children {
		if table.Name != "table:table" {
			continue
		}
		if err := l.ctx.Err(); err != nil {
			return err
		}
		name := table.Get("table:name")
		if b.sheets[name] != nil {
			return ErrInvalidOfficeDocument
		}
		if len(b.sheets) >= maxPages {
			return ErrOfficeTooLarge
		}
		s := &odsSheet{bookODF: b, table: table, cells: map[int]*odsCell{}, styleIDs: map[string]int{}}
		s.sheetPagination = sheetPagination{l: l, name: name, label: name, filename: d.Filename, firstPageNumber: 1, metadata: newSheetPrintData(map[int]xlsxCellPrintStyle{})}
		s.metadata.optimalRows = make(map[int]bool)
		s.metadata.defaultRowHeight = 15
		s.metadata.columnMetrics.defaultPoints = 64
		b.sheets[name] = s
		if err := s.readRows(table, false); err != nil {
			return fmt.Errorf("ODS sheet %q: %w", name, err)
		}
		if d.Style(table)["table:display"] != "false" && table.Get("table:print") != "false" {
			visible = append(visible, s)
		}
	}
	if len(visible) == 0 {
		return ErrInvalidOfficeDocument
	}
	budget := maxCells
	for _, s := range visible {
		if err := s.printODS(&budget); err != nil {
			return fmt.Errorf("ODS sheet %q: %w", s.name, err)
		}
	}
	if l.pdf.GetNumberOfPages() == 0 {
		return l.page()
	}
	return nil
}

func odsCount(n *odf.Node, key string, limit int) (int, error) {
	v := n.Get("table:" + key)
	if limit < 1 {
		return 0, ErrOfficeTooLarge
	}
	if v == "" {
		return 1, nil
	}
	count, err := strconv.ParseUint(v, 10, 64)
	if err != nil || count == 0 {
		return 0, ErrInvalidOfficeDocument
	}
	if count > uint64(limit) {
		return 0, ErrOfficeTooLarge
	}
	return int(count), nil
}

func odsHidden(n *odf.Node) bool {
	v := n.Get("table:visibility")
	return v == "collapse" || v == "filter"
}

func (s *odsSheet) readRows(parent *odf.Node, hidden bool) error {
	for _, n := range parent.Children {
		if err := s.l.ctx.Err(); err != nil {
			return err
		}
		switch n.Name {
		case "table:table-column-group", "table:table-columns", "table:table-header-columns", "table:table-row-group", "table:table-rows", "table:table-header-rows":
			firstCol, firstRow := len(s.columns)+1, s.row+1
			if err := s.readRows(n, hidden || n.Get("table:display") == "false"); err != nil {
				return err
			}
			if n.Name == "table:table-header-columns" {
				s.options.titleCols = sheetBand{firstCol, len(s.columns)}
			}
			if n.Name == "table:table-header-rows" {
				s.options.titleRows = sheetBand{firstRow, s.row}
			}
		case "table:table-column":
			count, err := odsCount(n, "number-columns-repeated", excelize.MaxColumns-len(s.columns))
			if err != nil {
				return err
			}
			s.bookODF.work -= count
			if s.bookODF.work < 0 {
				return ErrOfficeTooLarge
			}
			style := s.bookODF.Style(n)
			width := odf.Points(style["style:column-width"], s.metadata.columnMetrics.defaultPoints)
			if hidden || odsHidden(n) {
				width = 0
			}
			if width < 0 || width > 1e5 {
				return ErrInvalidOfficeDocument
			}
			m := &s.metadata.columnMetrics
			for range count {
				if style["fo:break-before"] == "page" && len(s.columns) > 0 {
					s.metadata.columnBreaks = append(s.metadata.columnBreaks, legacyxls.PageBreak{After: len(s.columns), Max: excelize.TotalRows - 1})
				}
				m.pointWidths = append(m.pointWidths, width)
				s.columns = append(s.columns, n.Get("table:default-cell-style-name"))
			}
		case "table:table-row":
			count, err := odsCount(n, "number-rows-repeated", excelize.TotalRows-s.row)
			if err != nil {
				return err
			}
			if err := s.readRow(n, count, hidden || odsHidden(n)); err != nil {
				return err
			}
			s.row += count
		case "table:shapes":
			if err := s.readDrawings(n, 1, 1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *odsSheet) readRow(row *odf.Node, count int, hidden bool) error {
	b := s.bookODF
	style := b.Style(row)
	height := odf.Points(style["style:row-height"], 0)
	if height < 0 || height > 1e5 {
		return ErrInvalidOfficeDocument
	}
	breakBefore := style["fo:break-before"] == "page"
	if hidden || height > 0 || breakBefore {
		s.rowSpans = append(s.rowSpans, odsRowSpan{first: s.row + 1, last: s.row + count, height: height, hidden: hidden, optimal: style["style:use-optimal-row-height"] == "true", breakBefore: breakBefore})
	}
	col := 0
	for _, n := range row.Children {
		if n.Name != "table:table-cell" && n.Name != "table:covered-table-cell" {
			continue
		}
		repeat, err := odsCount(n, "number-columns-repeated", excelize.MaxColumns-col)
		if err != nil {
			return err
		}
		start := col + 1
		col += repeat
		if n.Name == "table:covered-table-cell" && n.Get("table:style-name") == "" {
			continue
		}
		span, err := odsCount(n, "number-columns-spanned", excelize.MaxColumns-col+1)
		if err != nil {
			return err
		}
		rows, err := odsCount(n, "number-rows-spanned", excelize.TotalRows-s.row-count+1)
		if err != nil {
			return err
		}
		styleName := cmp.Or(n.Get("table:style-name"), row.Get("table:default-cell-style-name"))
		empty := len(n.Children) == 0 && n.Get("office:value-type") == "" && n.Get("table:formula") == "" && span == 1 && rows == 1
		if empty && styleName == "" {
			continue
		}
		if empty && (col == excelize.MaxColumns || s.row+count == excelize.TotalRows) {
			continue
		}
		if repeat > b.remaining/count || s.row+count+rows-1 > maxODSRows {
			return ErrOfficeTooLarge
		}
		b.remaining -= repeat * count
		proto := odsValue(n)
		if len(proto.text)+len(proto.raw)+len(proto.formula) > b.text/(repeat*count) {
			return ErrOfficeTooLarge
		}
		b.text -= (len(proto.text) + len(proto.raw) + len(proto.formula)) * repeat * count
		for y := s.row + 1; y <= s.row+count; y++ {
			if err := s.l.ctx.Err(); err != nil {
				return err
			}
			for x := start; x <= col; x++ {
				i := odsIndex(x, y)
				c := proto
				c.style = styleName
				if c.style == "" && x <= len(s.columns) {
					c.style = s.columns[x-1]
				}
				s.parseDate(&c)
				s.cells[i] = &c
				s.order = append(s.order, i)
				if span > 1 || rows > 1 {
					r := cellRange{x, y, x + span - 1, y + rows - 1}
					// Calc breaks pages by physical column width even when a
					// merge straddles the edge. Paint each visible slice.
					s.merges = append(s.merges, r)
				}
				if !hidden && len(n.Children) > 0 {
					if err := s.readDrawings(n, x, y); err != nil {
						return err
					}
				}
			}
		}
		s.metadata.cols = max(s.metadata.cols, col+span-1)
		s.metadata.rows = max(s.metadata.rows, s.row+count+rows-1)
	}
	return nil
}

// Worksheet addresses must fit a signed int on GOARCH=wasm.
const maxODSRows = (1<<31 - 1) / excelize.MaxColumns

func odsIndex(x, y int) int { return x + (y-1)*excelize.MaxColumns }

func odsValue(n *odf.Node) odsCell {
	c := odsCell{node: n, formula: n.Get("table:formula")}
	var ps []string
	for _, p := range n.Children {
		if p.Name == "text:p" || p.Name == "text:h" {
			ps = append(ps, p.Text())
		}
	}
	c.text = strings.Join(ps, "\n")
	switch n.Get("office:value-type") {
	case "date":
		c.raw = n.Get("office:date-value")
	case "time":
		c.raw = n.Get("office:time-value")
	case "boolean":
		c.raw = strings.ToUpper(n.Get("office:boolean-value"))
	case "string":
		c.raw = cmp.Or(n.Get("office:string-value"), c.text)
	default:
		c.raw = n.Get("office:value")
		c.numeric = c.raw != ""
	}
	if c.raw == "" && c.formula == "" {
		c.raw = c.text
	}
	if c.text == "" && !c.numeric && n.Get("office:value-type") != "date" && n.Get("office:value-type") != "time" {
		c.text = c.raw
	}
	return c
}

func (s *odsSheet) printODS(budget *int) error {
	m := &s.metadata
	if err := s.pageSettings(); err != nil {
		return err
	}
	if err := s.rowGeometry(); err != nil {
		return err
	}
	if err := s.drawingsODS(); err != nil {
		return err
	}
	s.drawings = m.collectDrawings()
	if len(s.options.areas) == 0 {
		if m.rows == 0 || m.cols == 0 {
			return nil
		}
		s.options.automaticArea = true
		s.options.areas = []cellRange{{1, 1, m.cols, m.rows}}
	}
	if m.rows > maxODSRows {
		return ErrOfficeTooLarge
	}
	if err := s.conditionalFormats(); err != nil {
		return err
	}
	s.rows = make([][]string, m.rows)
	slots := 0
	for _, i := range s.order {
		if err := s.l.ctx.Err(); err != nil {
			return err
		}
		c := s.cells[i]
		if c.formula != "" {
			m.formulaCells[i] = true
			s.calculate(c, 0)
		}
		id := s.cellStyle(c.style)
		style := m.styles[id]
		style.layout.Numeric = c.numeric
		m.cellStyles[i] = id
		m.cellFormats[i] = style.layout
		if style.fill.A != 0 && m.cellFills[i].A == 0 {
			m.cellFills[i] = style.fill
		}
		if style.color != ([3]uint8{}) {
			m.cellColors[i] = style.color
		}
		if c.text == "" && c.raw != "" {
			c.text = s.displayNumber(c, style.numberCode)
			s.bookODF.text -= len(c.text)
			if s.bookODF.text < 0 || s.bookODF.work < 0 {
				return ErrOfficeTooLarge
			}
		}
		if c.text == "" || m.hiddenRows[(i-1)/excelize.MaxColumns+1] {
			continue
		}
		if style.font != nil {
			m.richCells[i] = xlsxRichCell{font: style.font, runs: s.richRuns(c.node)}
			if s.bookODF.work < 0 {
				return ErrOfficeTooLarge
			}
		}
		y, x := (i-1)/excelize.MaxColumns, (i-1)%excelize.MaxColumns
		if x >= len(s.rows[y]) {
			delta := x + 1 - len(s.rows[y])
			slots += delta
			if slots > maxCells {
				return ErrOfficeTooLarge
			}
			s.rows[y] = append(s.rows[y], make([]string, delta)...)
		}
		s.rows[y][x] = c.text
		if m.optimalRows[y+1] {
			m.rowHeights[y+1] = max(m.rowHeights[y+1], odsCJKHeight(c.text, style.layout.FontSize))
		}
	}
	if s.options.automaticArea && !s.options.fitToPage {
		if err := s.printOverflow(); err != nil {
			return err
		}
	}
	return s.print(s.options, budget)
}

func odsFloat(raw string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

// In an automatic print range, text can spill past the final used column.
// Reuse the page planner's split-span handling to keep each glyph on one
// page. Mark the additional columns so panes with no actual spill are omitted.
func (s *odsSheet) printOverflow() error {
	m := &s.metadata
	area := &s.options.areas[0]
	if m.cols >= excelize.MaxColumns {
		return nil
	}
	s.scale = 1
	s.size = 10
	s.lineHeight = 13.5
	for j, row := range s.rows {
		if len(row) != m.cols || m.hiddenRows[j+1] {
			continue
		}
		col := len(row)
		i := odsIndex(col, j+1)
		f := m.cellFormats[i]
		style := m.styles[m.cellStyles[i]]
		if f.Wrap || f.Numeric || style.shrink || (f.Horizontal != biff.AlignLeft && f.Horizontal != biff.AlignGeneral) {
			continue
		}
		v := row[col-1]
		if v == "" || strings.Contains(v, "\n") {
			continue
		}
		lines, _, err := s.measureXLSXRichText(m.richCells[i], v, math.Inf(1))
		if err != nil {
			return err
		}
		if len(lines) != 1 {
			continue
		}
		need := lines[0].width + 2
		end := col - 1
		for need > 0 && end < excelize.MaxColumns {
			s.bookODF.work--
			if s.bookODF.work < 0 {
				return ErrOfficeTooLarge
			}
			end++
			width, err := m.columnMetrics.points(nil, s.name, end)
			if err != nil {
				return err
			}
			if end == col {
				if width == 0 {
					break
				}
				if need > width {
					visible, _, err := s.l.visibleSheetLine(lines[0], 2, width, need+1)
					if err != nil {
						return err
					}
					if len(visible.fragments) == 0 {
						break
					}
				}
			}
			need -= width
		}
		if end > col {
			s.centerAcross = append(s.centerAcross, cellRange{col, j + 1, end, j + 1})
			area.right = max(area.right, end)
		}
	}
	if area.right > m.cols {
		s.spillAfter = m.cols
	}
	return nil
}

type odsRowSpan struct {
	first, last                  int
	height                       float64
	hidden, optimal, breakBefore bool
}

// Expand row geometry only as far as it can affect the printed content.
// A style on an otherwise empty trailing region can cover a million rows.
func (s *odsSheet) rowGeometry() error {
	last := s.metadata.rows
	for _, area := range s.options.areas {
		last = max(last, area.bottom)
	}
	for _, draw := range s.draws {
		last = max(last, draw.y+maxMarkerWalk)
		if _, a, ok := odsRef(draw.node.Get("table:end-cell-address")); ok {
			last = max(last, a.bottom)
		}
	}
	last = min(last, maxODSRows)
	for _, span := range s.rowSpans {
		for y := span.first; y <= min(last, span.last); y++ {
			s.bookODF.work--
			if s.bookODF.work < 0 {
				return ErrOfficeTooLarge
			}
			if span.hidden {
				s.metadata.hiddenRows[y] = true
			}
			if span.height > 0 {
				s.metadata.rowHeights[y] = span.height
			}
			if span.optimal {
				s.metadata.optimalRows[y] = true
			}
			if span.breakBefore && y > 1 {
				s.metadata.rowBreaks = append(s.metadata.rowBreaks, legacyxls.PageBreak{After: y - 1, Max: excelize.MaxColumns - 1})
			}
		}
	}
	return nil
}

// Single-script CJK lines need the rich text painter's normal leading,
// plus room for cell insets. Mixed-script lines may combine a Latin
// ascender and CJK descender from different faces on one baseline.
func odsCJKHeight(text string, size float64) float64 {
	var cjk, latin bool
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r), unicode.Is(unicode.Katakana, r), unicode.Is(unicode.Hiragana, r), unicode.Is(unicode.Hangul, r):
			cjk = true
		case unicode.Is(unicode.Latin, r), r >= '0' && r <= '9':
			latin = true
		}
		if cjk && latin {
			break
		}
	}
	if !cjk {
		return 0
	}
	leading := 1.25
	if latin {
		leading = 1.45
	}
	return size*leading*float64(1+strings.Count(text, "\n")) + 1.2
}
