package docconvert

import (
	"cmp"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/legacyxls/biff"
	"github.com/hanxi/docconvert/internal/odf"
	"github.com/xuri/excelize/v2"
)

func (s *odsSheet) pageSettings() error {
	master, style := s.bookODF.Page(s.bookODF.Style(s.table)["style:master-page-name"])
	l := s.l
	l.width = odf.Points(style["fo:page-width"], pageWidth)
	l.height = odf.Points(style["fo:page-height"], pageHeight)
	if style["style:print-orientation"] == "landscape" && l.width < l.height {
		l.width, l.height = l.height, l.width
	}
	margin := odf.Points(style["fo:margin"], 54)
	l.left = odf.Points(style["fo:margin-left"], margin)
	l.right = odf.Points(style["fo:margin-right"], margin)
	l.top = odf.Points(style["fo:margin-top"], margin)
	l.bottom = odf.Points(style["fo:margin-bottom"], margin)
	if max(l.width, l.height) > 14400 || min(l.left, l.right, l.top, l.bottom) < 0 || l.left+l.right >= l.width || l.top+l.bottom >= l.height {
		return ErrInvalidOfficeDocument
	}
	s.headerOffset, s.footerOffset = l.top, l.bottom
	if master != nil {
		f := &excelize.HeaderFooterOptions{}
		for _, band := range []struct {
			name  string
			field *string
		}{
			{"header", &f.OddHeader}, {"header-left", &f.EvenHeader}, {"header-first", &f.FirstHeader},
			{"footer", &f.OddFooter}, {"footer-left", &f.EvenFooter}, {"footer-first", &f.FirstFooter},
		} {
			if n := master.Child("style:" + band.name); n != nil && n.Get("style:display") != "false" {
				*band.field = s.band(n)
			}
		}
		f.DifferentOddEven = f.EvenHeader != "" || f.EvenFooter != ""
		f.DifferentFirst = f.FirstHeader != "" || f.FirstFooter != ""
		f.EvenHeader = cmp.Or(f.EvenHeader, f.OddHeader)
		f.EvenFooter = cmp.Or(f.EvenFooter, f.OddFooter)
		f.FirstHeader = cmp.Or(f.FirstHeader, f.OddHeader)
		f.FirstFooter = cmp.Or(f.FirstFooter, f.OddFooter)
		s.furniture = f
	}
	o := &s.options
	o.overThenDown = style["style:print-page-order"] == "ltr"
	switch style["style:table-centering"] {
	case "horizontal":
		o.centerHorizontally = true
	case "vertical":
		s.centerVertically = true
	case "both":
		o.centerHorizontally = true
		s.centerVertically = true
	}
	for _, item := range strings.Fields(style["style:print"]) {
		switch item {
		case "grid":
			s.metadata.printGridlines = true
		case "headers":
			s.metadata.printHeadings = true
		}
	}
	positive := func(v string) int {
		i, err := strconv.ParseUint(v, 10, 16)
		if err != nil {
			return 0
		}
		return int(i)
	}
	s.firstPageNumber = max(1, positive(style["style:first-page-number"]))
	o.fit.width = positive(style["style:scale-to-X"])
	o.fit.height = positive(style["style:scale-to-Y"])
	o.fit.total = positive(style["style:scale-to-pages"])
	o.fitToPage = o.fit.width+o.fit.height+o.fit.total > 0
	s.metadata.printScale = 100
	if scale := positive(strings.TrimSuffix(style["style:scale-to"], "%")); scale > 0 {
		s.metadata.printScale = max(10, min(scale, 400))
	}
	for _, ref := range odsRanges(s.table.Get("table:print-ranges")) {
		sheet, area, ok := odsRef(ref)
		if !ok || sheet != "" && sheet != s.name {
			return fmt.Errorf("%w: invalid ODS print range", ErrInvalidOfficeDocument)
		}
		if area.bottom > maxODSRows || len(o.areas) >= maxPages {
			return ErrOfficeTooLarge
		}
		o.areas = append(o.areas, area)
	}
	return nil
}

// A sheet label may contain spaces or an escaped apostrophe.
func odsRanges(refs string) []string {
	var out []string
	start := 0
	quote := false
	for i, r := range refs {
		if r == '\'' {
			quote = !quote
		}
		if !quote && (r == ' ' || r == '\t' || r == '\r' || r == '\n') {
			if start < i {
				out = append(out, refs[start:i])
			}
			start = i + 1
		}
	}
	if start < len(refs) {
		out = append(out, refs[start:])
	}
	return out
}

func odsRef(ref string) (string, cellRange, bool) {
	first, last, pair := strings.Cut(ref, ":")
	parse := func(v string) (string, string) {
		pos := strings.LastIndexByte(v, '.')
		if pos < 0 {
			return "", v
		}
		sheet := strings.TrimPrefix(v[:pos], "$")
		return strings.ReplaceAll(strings.Trim(sheet, "'"), "''", "'"), v[pos+1:]
	}
	name, start := parse(first)
	if pair {
		other, end := parse(last)
		if other != "" && other != name {
			return "", cellRange{}, false
		}
		start += ":" + end
	}
	r, err := readRange(start)
	return name, r, err == nil && r.right <= excelize.MaxColumns && r.bottom <= excelize.TotalRows
}

func (s *odsSheet) band(n *odf.Node) string {
	var out strings.Builder
	var walk func(*odf.Node)
	walk = func(n *odf.Node) {
		switch n.Name {
		case "text:sheet-name":
			out.WriteString("&A")
		case "text:file-name":
			if s.filename != "" {
				out.WriteString("&F")
			}
		case "text:page-number":
			out.WriteString("&P")
		case "text:page-count":
			out.WriteString("&N")
		case "", "text:tab", "text:s", "text:line-break":
			out.WriteString(strings.ReplaceAll(n.Text(), "&", "&&"))
		default:
			switch n.Name {
			case "style:region-left":
				out.WriteString("&L")
			case "style:region-center":
				out.WriteString("&C")
			case "style:region-right":
				out.WriteString("&R")
			}
			p := false
			for _, c := range n.Children {
				if c.Name == "text:p" {
					if p {
						out.WriteByte('\n')
					}
					p = true
				}
				if c.Name == "" && n.Name != "text:p" && strings.HasPrefix(n.Name, "style:") {
					continue
				}
				walk(c)
			}
		}
	}
	walk(n)
	return out.String()
}

func odsColor(value string) color.NRGBA {
	r, g, b, ok := rgbColor(strings.TrimPrefix(value, "#"))
	if !ok {
		return color.NRGBA{}
	}
	return color.NRGBA{R: r, G: g, B: b, A: 255}
}

func (s *odsSheet) cellStyle(name string) int {
	if id, ok := s.styleIDs[name]; ok {
		return id
	}
	p := s.bookODF.Named("table-cell", name)
	style := xlsxCellPrintStyle{vertical: p["style:vertical-align"], numberCode: p["style:data-style-name"]}
	style.layout.Wrap = p["fo:wrap-option"] == "wrap"
	style.layout.HasAlignment = true
	style.shrink = !style.layout.Wrap && p["style:shrink-to-fit"] == "true"
	switch p["fo:text-align"] {
	case "center":
		style.layout.Horizontal = biff.AlignCenter
	case "right", "end":
		style.layout.Horizontal = biff.AlignRight
	case "left", "start":
		style.layout.Horizontal = biff.AlignLeft
	}
	switch style.vertical {
	case "middle":
		style.vertical = "center"
	case "", "automatic":
		style.vertical = "bottom"
	}
	font := &excelize.Font{
		Family: strings.Trim(cmp.Or(p["style:font-name"], p["fo:font-family"]), "'\""),
		Bold:   p["fo:font-weight"] == "bold", Italic: p["fo:font-style"] == "italic",
		Color: strings.TrimPrefix(p["fo:color"], "#"),
		Size:  min(409, max(1, odf.Points(p["fo:font-size"], 10))),
	}
	if line := p["style:text-underline-style"]; line != "" && line != "none" {
		font.Underline = "single"
	}
	if line := p["style:text-line-through-style"]; line != "" && line != "none" {
		font.Strike = true
	}
	style.font = font
	style.layout.FontSize = font.Size
	fg := odsColor(font.Color)
	style.color = [3]uint8{fg.R, fg.G, fg.B}
	style.fill = odsColor(p["fo:background-color"])
	if style.fill.A != 0 {
		style.pattern = 1
	}
	for _, side := range []string{"left", "right", "top", "bottom", "diagonalUp", "diagonalDown"} {
		v := cmp.Or(p["fo:border-"+side], p["fo:border"])
		if side == "diagonalUp" {
			v = p["style:diagonal-bl-tr"]
		}
		if side == "diagonalDown" {
			v = p["style:diagonal-tl-br"]
		}
		if v == "" || v == "none" {
			continue
		}
		b := excelize.Border{Type: side, Style: 1, Color: "000000"}
		for _, token := range strings.Fields(v) {
			switch token {
			case "double":
				b.Style = 6
			case "dashed":
				b.Style = 3
			case "dotted":
				b.Style = 4
			default:
				if strings.HasPrefix(token, "#") {
					b.Color = strings.TrimPrefix(token, "#")
				}
				if width := odf.Points(token, 0); width > 1.5 {
					b.Style = 5
				} else if width >= .8 {
					b.Style = 2
				}
			}
		}
		style.borders = append(style.borders, b)
	}
	id := len(s.styleIDs) + 1
	s.styleIDs[name] = id
	s.metadata.styles[id] = style
	return id
}

// Preserve Calc's saved display string where available. New formula results
// and machine-authored documents without text:p need their data style applied.
func (s *odsSheet) displayNumber(c *odsCell, name string) string {
	n, ok := odsFloat(c.raw)
	if !ok {
		return c.raw
	}
	style := s.bookODF.NamedNode("number", name)
	if style == nil {
		if c.node.Get("office:value-type") == "percentage" {
			return strconv.FormatFloat(n*100, 'f', -1, 64) + "%"
		}
		return c.raw
	}
	if style.Name == "number:date-style" || style.Name == "number:time-style" {
		return cmp.Or(s.formatDate(style, n), c.raw)
	}
	if style.Name == "number:percentage-style" {
		n *= 100
	}
	var b strings.Builder
	for _, item := range style.Children {
		s.bookODF.work--
		if s.bookODF.work < 0 || b.Len() > 65536 {
			s.bookODF.work = -1
			return ""
		}
		switch item.Name {
		case "number:text", "number:currency-symbol":
			b.WriteString(item.Text())
		case "number:number", "number:scientific-number":
			places := -1
			if raw := item.Get("number:decimal-places"); raw != "" {
				places, _ = strconv.Atoi(raw)
				places = max(0, min(places, 20))
			}
			if item.Name == "number:scientific-number" {
				b.WriteString(strconv.FormatFloat(n, 'E', places, 64))
				continue
			}
			num := strconv.FormatFloat(math.Abs(n), 'f', places, 64)
			integer, frac, decimal := strings.Cut(num, ".")
			if n < 0 {
				b.WriteByte('-')
			}
			if item.Get("number:grouping") == "true" {
				for len(integer) > 3 {
					count := (len(integer)-1)%3 + 1
					b.WriteString(integer[:count])
					b.WriteByte(',')
					integer = integer[count:]
				}
			}
			b.WriteString(integer)
			if decimal {
				b.WriteByte('.')
				b.WriteString(frac)
			}
		case "number:fraction":
			b.WriteString(xlsxProperFraction(n, 99))
		}
	}
	return cmp.Or(b.String(), c.raw)
}

// Preserve character styles within a cell. The shared painter checks that
// concatenating the runs reproduces the actual displayed value.
func (s *odsSheet) richRuns(n *odf.Node) []xlsxRichRun {
	var out []xlsxRichRun
	span := false
	for _, p := range n.Children {
		if p.Name != "text:p" && p.Name != "text:h" {
			continue
		}
		if len(out) > 0 {
			out = append(out, xlsxRichRun{Text: "\n"})
		}
		for _, part := range p.Children {
			s.bookODF.work--
			if s.bookODF.work < 0 {
				return nil
			}
			run := xlsxRichRun{Text: part.Text()}
			if part.Name == "text:span" || part.Name == "text:a" {
				span = true
				props := s.bookODF.Style(part)
				run.Style.Family.Name = props["style:font-name"]
				run.Style.Size.Points = odf.Points(props["fo:font-size"], 0)
				flag := func(prop, on string) *xlsxRunFlag {
					if prop == "" {
						return nil
					}
					return &xlsxRunFlag{Value: strconv.FormatBool(prop == on)}
				}
				run.Style.Bold = flag(props["fo:font-weight"], "bold")
				run.Style.Italic = flag(props["fo:font-style"], "italic")
				if v := props["style:text-underline-style"]; v != "" {
					run.Style.Underline = &xlsxRunFlag{Value: v}
				}
				if v := props["style:text-line-through-style"]; v != "" {
					run.Style.Strike = &xlsxRunFlag{Value: v}
				}
				if c := props["fo:color"]; odsColor(c).A != 0 {
					run.Style.Color = &struct {
						RGB     string  `xml:"rgb,attr"`
						Indexed *int    `xml:"indexed,attr"`
						Theme   *int    `xml:"theme,attr"`
						Tint    float64 `xml:"tint,attr"`
					}{RGB: strings.TrimPrefix(c, "#")}
				}
			}
			out = append(out, run)
		}
	}
	if !span {
		return nil
	}
	return out
}
