package docconvert

import (
	"image/color"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/odf"
)

func odtColor(v string) color.NRGBA {
	r, g, b, ok := rgbColor(strings.TrimPrefix(v, "#"))
	if !ok {
		return color.NRGBA{}
	}
	return color.NRGBA{R: r, G: g, B: b, A: 255}
}

func odtRGB(c color.NRGBA) uint32 { return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B) }

func odtRule(p map[string]string, side string) legacydoc.ParagraphRule {
	raw := p["fo:border-"+side]
	if raw == "" {
		raw = p["fo:border"]
	}
	var rule legacydoc.ParagraphRule
	for part := range strings.FieldsSeq(raw) {
		if part == "none" || part == "hidden" {
			return legacydoc.ParagraphRule{}
		}
		if c := odtColor(part); c.A != 0 {
			rule.RGB = odtRGB(c)
		} else if width := odf.Points(part, 0); width > 0 {
			rule.Width = min(width, 100)
		}
	}
	rule.Gap = odtSide(p, "fo:padding", side, 0)
	return rule
}

func odtSize(raw string, base float64) float64 {
	size := odf.Points(raw, base)
	if strings.HasSuffix(raw, "%") {
		if pct, err := strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64); err == nil && pct > 0 {
			size = base * pct / 100
		}
	}
	return min(1000, max(1, size))
}

func (r *odtReader) runStyle(p map[string]string, run legacydoc.FontSizeRun) legacydoc.FontSizeRun {
	run.Size = odtSize(p["fo:font-size"], run.Size)
	family := p["style:font-name"]
	if family == "" {
		family = strings.Trim(p["fo:font-family"], "'\"")
	}
	if family != "" || p["fo:font-weight"] != "" || p["fo:font-style"] != "" {
		bold, italic := run.Face.Bold(), odtItalic(run.Face)
		if v := p["fo:font-weight"]; v != "" {
			bold = v == "bold" || v == "700" || v == "800" || v == "900"
		}
		if v := p["fo:font-style"]; v != "" {
			italic = v == "italic" || v == "oblique"
		}
		run.Face = r.l.textFace(family, bold, italic)
	}
	if v := p["fo:color"]; v != "" {
		run.Foreground = odtColor(v)
	}
	if v := p["fo:background-color"]; v != "" {
		run.Highlight = odtColor(v)
	}
	if v := p["style:text-underline-style"]; v != "" {
		run.Underline = v != "none"
	}
	if v := p["style:text-line-through-style"]; v != "" {
		run.Strike = v != "none"
		run.DoubleStrike = run.Strike && p["style:text-line-through-type"] == "double"
	}
	if v := p["style:text-position"]; v != "" {
		switch {
		case strings.HasPrefix(v, "super"), strings.Contains(v, "%") && !strings.HasPrefix(v, "-") && !strings.HasPrefix(v, "0"):
			run.Script = 1
		case strings.HasPrefix(v, "sub"), strings.HasPrefix(v, "-"):
			run.Script = 2
		default:
			run.Script = 0
		}
	}
	if v := p["fo:font-variant"]; v != "" {
		run.SmallCaps = v == "small-caps"
	}
	if v := p["style:text-outline"]; v != "" {
		run.Effects.Outline = v == "true"
	}
	if v := p["fo:text-shadow"]; v != "" {
		run.Effects.Shadow = v != "none"
	}
	run.Spacing = odf.Points(p["fo:letter-spacing"], run.Spacing)
	return run
}

// A Writer paragraph may specify different typefaces, weights and sizes
// for Latin and East Asian text even within a single text node.
func (r *odtReader) asianRun(p map[string]string, base legacydoc.FontSizeRun) legacydoc.FontSizeRun {
	family := p["style:font-name-asian"]
	weight, style := p["style:font-weight-asian"], p["style:font-style-asian"]
	if family != "" || weight != "" || style != "" {
		bold, italic := base.Face.Bold(), odtItalic(base.Face)
		if weight != "" {
			bold = weight == "bold" || weight == "700"
		}
		if style != "" {
			italic = style == "italic" || style == "oblique"
		}
		base.Face = r.l.textFace(family, bold, italic)
	}
	base.Size = odtSize(p["style:font-size-asian"], base.Size)
	return base
}

func (r *odtReader) paragraph(n *odf.Node, f odtFlow) (legacydoc.Block, error) {
	p := r.Style(n)
	run := r.runStyle(p, legacydoc.FontSizeRun{Size: 12})
	if n.Name == "text:h" && p["fo:font-size"] == "" {
		level, _ := strconv.Atoi(n.Get("text:outline-level"))
		run.Size = max(12, 24-2*float64(max(1, level)))
		run.Face = r.l.textFace("", true, false)
	}
	b := legacydoc.Block{
		FontSize: run.Size, SingleLineHeightScale: 1.16, DefaultTab: odf.Points(p["style:tab-stop-distance"], 35.43),
		BeforeSpacing: odtSide(p, "fo:margin", "top", 0), AfterSpacing: odtSide(p, "fo:margin", "bottom", 0),
		LeftIndent: odtSide(p, "fo:margin", "left", 0), RightIndent: odtSide(p, "fo:margin", "right", 0),
		Alignment: p["fo:text-align"], PageBreakBefore: p["fo:break-before"] == "page" && !f.header,
		KeepLines: p["fo:keep-together"] == "always", KeepWithNext: p["fo:keep-with-next"] == "always",
		WidowControl: p["fo:widows"] != "" && p["fo:widows"] != "0",
		TopRule:      odtRule(p, "top"), BottomRule: odtRule(p, "bottom"),
	}
	if p["style:contextual-spacing"] == "true" {
		b.ContextualStyle = p["style:parent-style-name"]
		if b.ContextualStyle == "" {
			b.ContextualStyle = n.Get("text:style-name")
		}
	}
	if b.Alignment == "end" {
		b.Alignment = "right"
	}
	if b.DefaultTab <= 0 {
		b.DefaultTab = 35.43
	}
	b.FirstIndent = b.LeftIndent + odf.Points(p["fo:text-indent"], 0)
	if v := p["fo:line-height"]; v != "" && v != "normal" {
		if strings.HasSuffix(v, "%") {
			b.SingleLineHeightScale = 1.16 * odtSize(v, 100) / 100
		} else if height := odf.Points(v, 0); height > 0 {
			b.LineSpacing = legacydoc.LineSpacing{Set: true, Amount: -int16(min(32767, math.Round(height*20)))}
		}
	} else if v := odf.Points(p["style:line-height-at-least"], 0); v > 0 {
		b.LineSpacing = legacydoc.LineSpacing{Set: true, Amount: int16(min(32767, math.Round(v*20)))}
	} else {
		b.SingleLineHeightScale += odf.Points(p["style:line-spacing"], 0) / run.Size
	}
	if style := r.NamedNode("paragraph", n.Get("text:style-name")); style != nil {
		for _, tab := range style.Child("style:paragraph-properties").Child("style:tab-stops").All("style:tab-stop") {
			if len(b.Tabs) >= 128 {
				return b, ErrOfficeTooLarge
			}
			x := odf.Points(tab.Get("style:position"), 0) * 20
			if x <= 0 || x > 32767 {
				continue
			}
			var align legacydoc.TabAlignment
			switch tab.Get("style:type") {
			case "right":
				align = legacydoc.TabRight
			case "center":
				align = legacydoc.TabCenter
			case "char":
				align = legacydoc.TabDecimal
			}
			b.Tabs = append(b.Tabs, legacydoc.TabStop{Position: int16(math.Round(x)), Alignment: align})
		}
	}
	if len(f.levels) > 0 {
		b.LeftIndent = max(b.LeftIndent, f.listIndent)
		b.FirstIndent = b.LeftIndent
		if f.prefix != "" {
			b.FirstIndent += f.hanging
			b.Tabs = []legacydoc.TabStop{{Position: int16(min(32767, 20*b.LeftIndent))}}
		}
	}
	if n.Child("text:note") != nil && n.Child("draw:frame") != nil {
		// The mixed-note compositor accepts inline artwork only.
		f.inlineDrawings = true
	}
	para := odtParagraph{odtReader: r, flow: f, block: &b}
	if err := para.write(f.prefix, run); err != nil {
		return b, err
	}
	if strings.HasPrefix(n.Name, "draw:") {
		if err := para.drawing(n, run); err != nil {
			return b, err
		}
	} else if err := para.inline(n, run, r.asianRun(p, run), p["fo:text-transform"]); err != nil {
		return b, err
	}
	b.Text = para.text.String()
	return b, nil
}

type odtParagraph struct {
	*odtReader
	flow  odtFlow
	block *legacydoc.Block
	text  strings.Builder
}

func (p *odtParagraph) write(value string, run legacydoc.FontSizeRun) error {
	if value == "" {
		return nil
	}
	p.budget -= len(value)
	if len(p.block.FontSizes) >= 100000 {
		return ErrOfficeTooLarge
	}
	if p.budget < 0 {
		return ErrOfficeTooLarge
	}
	p.text.WriteString(value)
	run.End = p.text.Len()
	p.block.FontSizes = append(p.block.FontSizes, run)
	return nil
}

func (p *odtParagraph) writeText(value string, run, asian legacydoc.FontSizeRun) error {
	if run == asian {
		return p.write(value, run)
	}
	start := 0
	active := run
	for i, ch := range value {
		next := run
		if ch >= 0x2e80 && (unicode.Is(unicode.Han, ch) || unicode.Is(unicode.Katakana, ch) || unicode.Is(unicode.Hiragana, ch) || unicode.Is(unicode.Hangul, ch) || ch >= 0x3000 && ch <= 0x303f || ch >= 0xff00 && ch <= 0xffef) {
			next = asian
		}
		if next != active {
			if err := p.write(value[start:i], active); err != nil {
				return err
			}
			active, start = next, i
		}
	}
	return p.write(value[start:], active)
}

func (p *odtParagraph) inline(n *odf.Node, run, asian legacydoc.FontSizeRun, transform string) error {
	for _, c := range n.Children {
		p.work--
		if p.work < 0 {
			return ErrOfficeTooLarge
		}
		if p.work%256 == 0 && p.l.ctx.Err() != nil {
			return p.l.ctx.Err()
		}
		var value string
		switch c.Name {
		case "":
			value = c.Value
		case "text:s":
			count := 1
			if raw := c.Get("text:c"); raw != "" {
				i, err := strconv.Atoi(raw)
				if err != nil || i <= 0 || i > p.budget {
					return ErrOfficeTooLarge
				}
				count = i
			}
			value = strings.Repeat(" ", count)
		case "text:tab":
			value = "\t"
		case "text:line-break":
			value = "\n"
		case "text:soft-page-break", "office:annotation", "office:annotation-end", "text:change-start", "text:change-end", "text:change", "text:bookmark-end", "text:reference-mark", "text:reference-mark-start", "text:reference-mark-end", "text:ruby-text", "text:hidden-paragraph", "text:alphabetical-index-mark", "text:alphabetical-index-mark-start", "text:alphabetical-index-mark-end":
			continue
		case "text:bookmark", "text:bookmark-start":
			if name := c.Get("text:name"); name != "" && !p.flow.nested && !p.flow.header {
				p.block.Bookmarks = append(p.block.Bookmarks, name)
			}
		case "text:file-name":
			value = p.Filename
			if value == "" {
				value = c.Text()
			}
		case "text:page-number", "text:page-count":
			if p.flow.header {
				if c.Name == "text:page-number" {
					value = string(legacydoc.PageNumberMarker)
				} else {
					value = string(legacydoc.PageCountMarker)
				}
			} else {
				value = c.Text()
			}
		case "text:a", "text:span":
			next := run
			props := p.Style(c)
			if props["text:display"] == "none" {
				continue
			}
			if c.Name == "text:a" {
				if u, err := url.Parse(c.Get("xlink:href")); err == nil && strings.HasPrefix(c.Get("xlink:href"), "#") && u.Fragment != "" {
					next.Link = "#" + u.Fragment
					next.Underline = true
					next.Foreground = odtColor("#0000ee")
				} else if err == nil && ((u.Host != "" && (u.Scheme == "http" || u.Scheme == "https")) || u.Scheme == "mailto") {
					next.Link = u.String()
					next.Underline = true
					next.Foreground = odtColor("#0000ee")
				}
			}
			effect := transform
			if v := props["fo:text-transform"]; v != "" {
				effect = v
			}
			nextAsian := asian
			if c.Name == "text:a" {
				nextAsian.Link, nextAsian.Underline, nextAsian.Foreground = next.Link, next.Underline, next.Foreground
			}
			if err := p.inline(c, p.runStyle(props, next), p.asianRun(props, p.runStyle(props, nextAsian)), effect); err != nil {
				return err
			}
		case "text:note":
			if body := c.Child("text:note-body"); body != nil {
				p.notes++
				note := &legacydoc.Note{Number: int64(p.notes), Endnote: c.Get("text:note-class") == "endnote"}
				if mark := c.Child("text:note-citation"); mark != nil {
					note.Symbol = mark.Text()
				}
				blocks, err := p.content(body, odtFlow{nested: true, width: p.flow.width})
				if err != nil {
					return err
				}
				note.Blocks = blocks
				p.block.Notes = append(p.block.Notes, legacydoc.NoteRef{Offset: p.text.Len(), Note: note})
				if p.flow.nested {
					marker := run
					marker.Script = 1
					number := note.Symbol
					if number == "" {
						number = strconv.Itoa(p.notes)
						note.Symbol = number
					}
					if err := p.write(number, marker); err != nil {
						return err
					}
				}
			}
		case "draw:frame", "draw:rect", "draw:ellipse", "draw:line", "draw:custom-shape":
			if err := p.drawing(c, run); err != nil {
				return err
			}
		case "text:hidden-text":
			if c.Get("text:is-hidden") != "true" {
				value = c.Text()
			}
		default:
			if err := p.inline(c, run, asian, transform); err != nil {
				return err
			}
		}
		switch transform {
		case "uppercase":
			value = strings.ToUpper(value)
		case "lowercase":
			value = strings.ToLower(value)
		}
		if err := p.writeText(value, run, asian); err != nil {
			return err
		}
	}
	return nil
}

func odtItalic(face legacydoc.FontFace) bool {
	if face >= legacydoc.DocumentFont {
		return face&2 != 0
	}
	if face >= legacydoc.DocumentFont {
		return face&2 != 0
	}
	switch face {
	case legacydoc.DejaVuSansOblique, legacydoc.DejaVuSansBoldOblique, legacydoc.LiberationSerifItalic, legacydoc.LiberationSerifBoldItalic, legacydoc.LiberationSansItalic, legacydoc.LiberationSansBoldItalic, legacydoc.LiberationMonoItalic, legacydoc.LiberationMonoBoldItalic, legacydoc.CarlitoItalic, legacydoc.CarlitoBoldItalic, legacydoc.CaladeaItalic, legacydoc.CaladeaBoldItalic:
		return true
	}
	return false
}
