package docconvert

import (
	"cmp"
	"image/color"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/odf"
	"github.com/hanxi/docconvert/internal/slidegeom"
)

func odpColor(s string) color.NRGBA {
	r, g, b, ok := rgbColor(strings.TrimPrefix(s, "#"))
	if !ok {
		return color.NRGBA{}
	}
	return color.NRGBA{R: r, G: g, B: b, A: 255}
}

func odpFraction(s string, def float64) float64 {
	v, ok := strings.CutSuffix(s, "%")
	if !ok {
		return def
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(n) || math.Abs(n) > 10000 {
		return def
	}
	return n / 100
}

func odpFontSize(style map[string]string, parent float64) float64 {
	v := style["fo:font-size"]
	return min(400, max(1, odf.Points(v, parent*odpFraction(v, 1))))
}

func (s *odpDeck) field(n *odf.Node) string {
	switch n.Name {
	case "text:page-number", "presentation:page-number":
		return strconv.Itoa(s.number)
	case "text:file-name":
		return s.Filename
	case "text:page-name":
		return s.page.Get("draw:name")
	case "presentation:footer", "presentation:date-time", "presentation:header":
		name := s.page.Get("presentation:use-" + strings.TrimPrefix(n.Name, "presentation:") + "-name")
		return s.defs[[2]string{n.Name + "-decl", name}].Text()
	}
	return n.Text()
}

// Allow links to printable slides and inert, explicitly supported URI types.
// Only emit a PDF link. Never open the URI during conversion.
func (s *odpDeck) hyperlink(raw string) string {
	if len(raw) > 4096 {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return ""
	}
	if strings.HasPrefix(raw, "#") && s.anchors[u.Fragment] {
		return "#" + u.Fragment
	}
	switch u.Scheme {
	case "http", "https":
		if u.Hostname() != "" {
			return u.String()
		}
	case "mailto":
		if u.Opaque != "" {
			return u.String()
		}
	}
	return ""
}

// Resolve the actual characters and effective style before line breaking.
// Text runs are measured by the same wordRunBuilder used for PPTX slides.
func (s *odpDeck) inline(l *layout, b *wordRunBuilder, n *odf.Node, style map[string]string, size float64, link string) error {
	s.work--
	if s.work < 0 {
		return ErrOfficeTooLarge
	}
	switch n.Name {
	case "office:annotation", "text:bookmark", "text:bookmark-start", "text:bookmark-end":
		return nil
	case "text:p", "text:h", "text:span", "text:a", "text:ruby-base":
		if n.Name == "text:span" || n.Name == "text:a" {
			own := s.Style(n)
			if own["text:display"] == "none" {
				return nil
			}
			size = odpFontSize(own, size)
			style = odpMerge(style, own)
		}
		if n.Name == "text:a" {
			link = s.hyperlink(n.Get("xlink:href"))
		}
		for _, child := range n.Children {
			if err := s.inline(l, b, child, style, size, link); err != nil {
				return err
			}
		}
		return nil
	}
	text := s.field(n)
	if text == "" {
		return nil
	}
	s.text -= len(text) + len(link)
	if s.text < 0 {
		return ErrOfficeTooLarge
	}
	switch style["fo:text-transform"] {
	case "uppercase":
		text = strings.ToUpper(text)
	case "lowercase":
		text = strings.ToLower(text)
	}
	b.link = link
	b.foreground = odpColor(style["fo:color"])
	if b.foreground.A == 0 {
		b.foreground = color.NRGBA{A: 255}
	}
	b.highlight = odpColor(style["fo:background-color"])
	b.spacing = odf.Points(style["fo:letter-spacing"], 0)
	b.underline = cmp.Or(style["style:text-underline-style"], "none") != "none" || link != ""
	b.strike = cmp.Or(style["style:text-line-through-style"], "none") != "none"
	b.doubleStrike = style["style:text-line-through-type"] == "double"
	b.smallCaps = style["fo:font-variant"] == "small-caps"
	b.script = 0
	pos, _, _ := strings.Cut(style["style:text-position"], " ")
	if pos == "super" || odpFraction(pos, 0) > 0 {
		b.script = 1
	}
	if pos == "sub" || odpFraction(pos, 0) < 0 {
		b.script = 2
	}
	family := strings.Trim(cmp.Or(style["style:font-name"], style["fo:font-family"], "Liberation Sans"), "'\"")
	weight, _ := strconv.Atoi(style["fo:font-weight"])
	face := l.textFace(family, style["fo:font-weight"] == "bold" || weight >= 600, style["fo:font-style"] == "italic" || style["fo:font-style"] == "oblique")
	return l.appendPPTText(b, text, text, 0, size, face)
}

type odpParagraph struct {
	node      *odf.Node
	level     int
	marker    string
	listStyle *odf.Node
}

func (s *odpDeck) paragraphs(n *odf.Node, list string, level int, out *[]odpParagraph) {
	for _, child := range n.Children {
		switch child.Name {
		case "text:p", "text:h":
			*out = append(*out, odpParagraph{node: child, level: level})
		case "text:list":
			name := cmp.Or(child.Get("text:style-name"), list)
			def := s.defs[[2]string{"text:list-style", name}]
			var label *odf.Node
			if def != nil {
				for _, entry := range def.Children {
					if entry.Get("text:level") == strconv.Itoa(level+1) {
						label = entry
						break
					}
				}
			}
			num, _ := strconv.Atoi(label.Get("text:start-value"))
			for _, item := range child.Children {
				if item.Name != "text:list-item" && item.Name != "text:list-header" {
					continue
				}
				begin := len(*out)
				s.paragraphs(item, name, level+1, out)
				if begin == len(*out) || item.Name == "text:list-header" || (*out)[begin].level != level+1 {
					continue
				}
				if start, err := strconv.Atoi(item.Get("text:start-value")); err == nil {
					num = start
				}
				num = max(1, num)
				p := &(*out)[begin]
				p.listStyle = label
				if label == nil || label.Name == "text:list-level-style-bullet" {
					p.marker = cmp.Or(label.Get("text:bullet-char"), "•")
				} else if f := label.Get("style:num-format"); f != "" {
					kind := map[string]string{"A": "alphaUc", "a": "alphaLc", "I": "romanUc", "i": "romanLc"}[f]
					p.marker = label.Get("style:num-prefix") + pptNumberLabel(cmp.Or(kind, "arabic")+"Plain", num) + label.Get("style:num-suffix")
				}
				num++
			}
		}
	}
}

func (s *odpDeck) textBox(l *layout, n *odf.Node, style map[string]string, x, y, w, h float64) error {
	var ps []odpParagraph
	s.paragraphs(n, style["style:list-style-name"], 0, &ps)
	s.work -= len(ps)
	if s.work < 0 {
		return ErrOfficeTooLarge
	}
	if len(ps) == 0 {
		return nil
	}
	switch style["style:writing-mode"] {
	case "tb-rl", "tb-lr":
		m := slidegeom.Around(x+w/2, y+h/2, h, w, 1, 1, 90, false, false)
		return l.drawSlideShape(m, h, w, 0, func(layer *layout, a, b float64) error { return s.textFrame(layer, ps, style, a, b, h, w) })
	}
	return s.textFrame(l, ps, style, x, y, w, h)
}

func (s *odpDeck) textFrame(l *layout, ps []odpParagraph, style map[string]string, x, y, w, h float64) error {
	inset := func(side string) float64 {
		return odf.Points(cmp.Or(style["fo:padding-"+side], style["fo:padding"]), 0)
	}
	frame := &pptTextFrame{left: inset("left"), right: inset("right"), top: inset("top"), bottom: inset("bottom")}
	width := max(1, w-frame.left-frame.right)
	if style["fo:wrap-option"] == "no-wrap" {
		width = math.Inf(1)
	}
	for _, p := range ps {
		if err := l.ctx.Err(); err != nil {
			return err
		}
		own := s.Style(p.node)
		st := odpMerge(style, own)
		size := odpFontSize(own, odpFontSize(style, 18))
		var b wordRunBuilder
		if err := s.inline(l, &b, p.node, st, size, ""); err != nil {
			return err
		}
		left, right := odf.Points(st["fo:margin-left"], 0), odf.Points(st["fo:margin-right"], 0)
		indent := odf.Points(st["fo:text-indent"], 0)
		first := max(0, left+indent)
		var bullet pptBulletMark
		if p.marker != "" {
			props := p.listStyle.Child("style:list-level-properties")
			if left == 0 {
				first = odf.Points(props.Get("text:space-before"), size*float64(p.level-1))
				left = first + odf.Points(props.Get("text:min-label-width"), size)
			}
			s.text -= len(p.marker)
			if s.text < 0 {
				return ErrOfficeTooLarge
			}
			var mark wordRunBuilder
			mark.foreground = odpColor(st["fo:color"])
			if mark.foreground.A == 0 {
				mark.foreground = color.NRGBA{A: 255}
			}
			runSize := size
			if len(b.runs) > 0 {
				runSize = b.runs[0].size
			}
			labelSize := runSize * odpFraction(p.listStyle.Child("style:text-properties").Get("fo:font-size"), 1)
			labelSize = min(400, max(1, labelSize))
			if err := l.appendWordText(&mark, p.marker, labelSize, l.textFace("Liberation Sans", false, false)); err != nil {
				return err
			}
			text := mark.text(labelSize)
			line, err := l.measureWordRunLine(text, officeLine{end: len(text.text)})
			if err != nil {
				return err
			}
			bullet = pptBulletMark{text: line, width: line.width, height: line.size}
			left = max(left, first+line.width+size*.2)
		}
		markX := first
		if p.marker != "" {
			first = left
		}
		lines, err := l.wordRunLinesWithFirstWidth(b.text(size), max(1, width-left-right), max(1, width-first-right))
		if err != nil {
			return err
		}
		align := cmp.Or(st["fo:text-align"], st["draw:textarea-horizontal-align"])
		if align == "end" {
			align = "right"
		}
		before, after := odf.Points(st["fo:margin-top"], 0), odf.Points(st["fo:margin-bottom"], 0)
		for i, line := range lines {
			height := max(1, odf.Points(st["fo:line-height"], line.size*1.18*odpFraction(st["fo:line-height"], 1)))
			part := pptTextLine{line: line, left: left, right: right, height: height, align: align}
			if i == 0 {
				part.left, part.bullet, part.markX = first, bullet, markX
				part.before = before
			}
			if i == len(lines)-1 {
				part.after = after
			}
			frame.height += height + part.before + part.after
			frame.lines = append(frame.lines, part)
			frame.width = max(frame.width, line.width+part.left+part.right)
		}
	}
	anchor := map[string]string{"middle": "ctr", "center": "ctr", "bottom": "b"}[cmp.Or(style["draw:textarea-vertical-align"], style["style:vertical-align"])]
	if style["style:shrink-to-fit"] == "true" || style["draw:fit-to-size"] == "true" {
		scale := min(1, w/max(1, frame.width+frame.left+frame.right), h/max(1, frame.height+frame.top+frame.bottom))
		if scale < 1 && scale > 0 {
			return l.drawSlideShape(slidegeom.Matrix{A: scale, D: scale, X: x, Y: y}, w/scale, h/scale, 0, func(layer *layout, a, b float64) error {
				return layer.drawPPTTextFrame(frame, a, b, w/scale, h/scale, anchor)
			})
		}
	}
	return l.drawPPTTextFrame(frame, x, y, w, h, anchor)
}
