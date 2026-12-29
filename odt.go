package docconvert

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/odf"
	"github.com/hanxi/docconvert/internal/officeart"
)

// ODT and binary Word both produce flowing paragraphs, section breaks and
// header/footer stories. Keep XML and style resolution out of pagination.
type odtReader struct {
	*odf.Document
	l                           *layout
	drawings                    *odpDeck
	pictures                    map[*odf.Node]officeart.Picture
	pictureBytes                int
	sections                    []legacydoc.Section
	master                      string
	masters                     map[string]legacydoc.Section
	lists                       map[string]*odf.Node
	numbering                   map[string]int
	notes                       int
	budget, cells, blocks, work int
}

func (l *layout) renderODT(d *odf.Document) error {
	r := &odtReader{
		Document: d, l: l, masters: make(map[string]legacydoc.Section),
		lists: make(map[string]*odf.Node), numbering: make(map[string]int),
		budget: maxText, cells: 50_000, blocks: 100_000, work: 1_000_000,
	}
	for _, root := range []*odf.Node{d.Styles, d.Content} {
		if root == nil {
			continue
		}
		for _, style := range root.All("text:list-style") {
			r.lists[style.Get("style:name")] = style
		}
	}
	if err := r.newSection("", nil); err != nil {
		return err
	}
	if err := r.body(d.Body); err != nil {
		return err
	}
	// A multi-column section can only use the column compositor for
	// flowing text. Preserve all objects if a page needs a single column.
	for i := range r.sections {
		s := &r.sections[i]
		for j := 1; j < len(s.Blocks); j++ {
			prev, curr := &s.Blocks[j-1], &s.Blocks[j]
			if curr.ContextualStyle != "" && curr.ContextualStyle == prev.ContextualStyle {
				prev.AfterSpacing = 0
				curr.BeforeSpacing = 0
			}
		}
		if len(s.Columns) < 2 {
			continue
		}
		for _, b := range s.Blocks {
			if len(b.Floating)+len(b.Notes)+len(b.Cells) > 0 || !b.Image.Empty() {
				s.Columns = nil
				l.warnings[OfficeLayoutChanged] = true
				break
			}
		}
	}
	r.resolveBookmarks()
	total := 1
	// Field widths may change when the page count grows to another digit.
	// Use a scratch layout for these passes so no output needs to be rewound.
	if needsWordPageCount(r.sections) {
		for range 3 {
			scratch, err := newOfficeLayout(l.ctx, l.warnings, l.font)
			if err != nil {
				return err
			}
			scratch.fontData, scratch.resolveFont = l.fontData, l.resolveFont
			scratch.substituteFonts, scratch.documentFaces = l.substituteFonts, l.documentFaces
			if err = scratch.renderLegacyWord(r.sections, total); err != nil {
				return err
			}
			count := scratch.pdf.GetNumberOfPages()
			if count == total {
				break
			}
			total = count
		}
	}
	return l.renderLegacyWord(r.sections, total)
}

func odtSide(style map[string]string, prop, side string, def float64) float64 {
	return odf.Points(style[prop+"-"+side], odf.Points(style[prop], def))
}

func (r *odtReader) page(name string) (legacydoc.Section, error) {
	if s, ok := r.masters[name]; ok {
		return s, nil
	}
	master, style := r.Page(name)
	s := legacydoc.Section{Width: odf.Points(style["fo:page-width"], pageWidth), Height: odf.Points(style["fo:page-height"], pageHeight), NumberFormat: odtNumberFormat(style["style:num-format"])}
	if style["style:print-orientation"] == "landscape" && style["fo:page-width"] == "" {
		s.Width, s.Height = s.Height, s.Width
	}
	s.Left, s.Right = odtSide(style, "fo:margin", "left", 56.69), odtSide(style, "fo:margin", "right", 56.69)
	s.Top, s.Bottom = odtSide(style, "fo:margin", "top", 56.69), odtSide(style, "fo:margin", "bottom", 56.69)
	if s.Width > 14400 || s.Height > 14400 || s.Width-s.Left-s.Right < 1 || s.Height-s.Top-s.Bottom < 1 || min(s.Left, s.Top, s.Right, s.Bottom) < 0 {
		return s, fmt.Errorf("%w: ODT page margins or size", ErrInvalidOfficeDocument)
	}
	s.HeaderDistance, s.FooterDistance = s.Top, s.Bottom
	s.Background = odtColor(style["fo:background-color"])
	layout := r.NamedNode("page-layout", master.Get("style:page-layout-name"))
	for _, v := range []struct {
		name   string
		height *float64
	}{
		{"style:header-style", &s.Top}, {"style:footer-style", &s.Bottom},
	} {
		header := layout.Child(v.name).Child("style:header-footer-properties")
		*v.height += max(0, odf.Points(header.Get("fo:min-height"), 0))
	}
	if s.Top+s.Bottom >= s.Height {
		return s, ErrInvalidOfficeDocument
	}
	if master != nil {
		for i, tag := range []string{"header-left", "header", "footer-left", "footer", "header-first", "footer-first"} {
			story := master.Child("style:" + tag)
			if story == nil {
				continue
			}
			s.Furniture[i] = []legacydoc.Block{}
			s.FirstPage = s.FirstPage || i >= legacydoc.FirstHeader
			s.FacingPages = s.FacingPages || i == legacydoc.EvenHeader || i == legacydoc.EvenFooter
			if story.Get("style:display") == "false" {
				continue
			}
			var err error
			s.Furniture[i], err = r.content(story, odtFlow{width: s.Width - s.Left - s.Right, header: true})
			if err != nil {
				return s, err
			}
		}
		for _, pair := range [][2]int{{legacydoc.EvenHeader, legacydoc.OddHeader}, {legacydoc.EvenFooter, legacydoc.OddFooter}, {legacydoc.FirstHeader, legacydoc.OddHeader}, {legacydoc.FirstFooter, legacydoc.OddFooter}} {
			if s.Furniture[pair[0]] == nil {
				s.Furniture[pair[0]] = s.Furniture[pair[1]]
			}
		}
	}
	r.masters[name] = s
	return s, nil
}

func (r *odtReader) newSection(name string, columns *odf.Node) error {
	s, err := r.page(name)
	if err != nil {
		return err
	}
	if len(r.sections) > 0 && r.master != name {
		s.Break = 2
	}
	if columns == nil {
		master, _ := r.Page(name)
		columns = r.NamedNode("page-layout", master.Get("style:page-layout-name")).Child("style:page-layout-properties").Child("style:columns")
	}
	if columns != nil {
		n, err := strconv.Atoi(columns.Get("fo:column-count"))
		if n > 44 {
			return ErrOfficeTooLarge
		}
		if err == nil && n > 1 {
			gap := odf.Points(columns.Get("fo:column-gap"), 12)
			width := (s.Width - s.Left - s.Right - float64(n-1)*gap) / float64(n)
			if width <= 0 || gap < 0 {
				return ErrInvalidOfficeDocument
			}
			for i := range n {
				s.Columns = append(s.Columns, legacydoc.Column{Left: s.Left + float64(i)*(width+gap), Width: width})
			}
		}
	}
	r.master = name
	r.pushSection(s)
	return nil
}

func (r *odtReader) pushSection(s legacydoc.Section) {
	s.Blocks = nil
	if len(r.sections) > 0 && len(r.current().Blocks) == 0 {
		*r.current() = s
	} else {
		r.sections = append(r.sections, s)
	}
}

func (r *odtReader) current() *legacydoc.Section { return &r.sections[len(r.sections)-1] }

func (r *odtReader) body(root *odf.Node) error {
	for _, n := range root.Children {
		if n.Name == "" {
			continue
		}
		if err := r.l.ctx.Err(); err != nil {
			return err
		}
		if n.Name == "text:section" {
			if n.Get("text:display") == "none" || n.Get("text:is-hidden") == "true" {
				continue
			}
			prev, prevMaster := *r.current(), r.master
			var cols *odf.Node
			if style := r.NamedNode("section", n.Get("text:style-name")); style != nil {
				if p := style.Child("style:section-properties"); p != nil {
					cols = p.Child("style:columns")
				}
			}
			if cols != nil {
				if err := r.newSection(prevMaster, cols); err != nil {
					return err
				}
			}
			if err := r.body(n); err != nil {
				return err
			}
			if cols != nil {
				r.master = prevMaster
				prev.Break = 0
				r.pushSection(prev)
			}
			continue
		}
		p := r.Style(n)
		if name := p["style:master-page-name"]; name != "" && name != r.master {
			if err := r.newSection(name, nil); err != nil {
				return err
			}
		}
		s := r.current()
		if v, err := strconv.ParseInt(p["style:page-number"], 10, 32); err == nil && v > 0 {
			if len(s.Blocks) > 0 {
				next := *s
				next.Break = 2
				r.pushSection(next)
				s = r.current()
			}
			s.RestartNumber, s.StartingNumber = true, v
		}
		blocks, err := r.block(n, odtFlow{width: s.Width - s.Left - s.Right})
		if err != nil {
			return err
		}
		if len(blocks) > 0 {
			switch p["fo:break-before"] {
			case "column":
				s.Blocks = append(s.Blocks, legacydoc.Block{ColumnBreak: true})
			case "page":
				blocks[0].PageBreakBefore = true
			}
			s.Blocks = append(s.Blocks, blocks...)
			if kind := p["fo:break-after"]; kind == "page" || kind == "column" {
				if kind == "column" {
					s.Blocks = append(s.Blocks, legacydoc.Block{ColumnBreak: true})
				} else {
					next := *s
					next.Break = 2
					r.pushSection(next)
				}
			}
		}
	}
	return nil
}

type odtFlow struct {
	inlineDrawings      bool
	width               float64
	header              bool
	nested              bool
	list                string
	levels              []string
	prefix              string
	listIndent, hanging float64
}

func (r *odtReader) content(n *odf.Node, flow odtFlow) ([]legacydoc.Block, error) {
	var result []legacydoc.Block
	r.work -= len(n.Children)
	if r.work < 0 {
		return nil, ErrOfficeTooLarge
	}
	for _, child := range n.Children {
		blocks, err := r.block(child, flow)
		if err != nil {
			return nil, err
		}
		if len(blocks) > 0 {
			flow.prefix = ""
		}
		result = append(result, blocks...)
	}
	return result, nil
}

func (r *odtReader) block(n *odf.Node, flow odtFlow) ([]legacydoc.Block, error) {
	if err := r.l.ctx.Err(); err != nil {
		return nil, err
	}
	if n.Name == "" {
		return nil, nil
	}
	r.blocks--
	if r.blocks < 0 {
		return nil, ErrOfficeTooLarge
	}
	switch n.Name {
	case "text:p", "text:h", "draw:frame", "draw:rect", "draw:ellipse", "draw:line", "draw:custom-shape":
		if n.Child("text:hidden-paragraph").Get("text:is-hidden") == "true" || n.Get("text:display") == "none" {
			return nil, nil
		}
		b, err := r.paragraph(n, flow)
		if err != nil {
			return nil, err
		}
		return []legacydoc.Block{b}, nil
	case "text:list":
		return r.list(n, flow)
	case "table:table":
		return r.table(n, flow)
	case "text:table-of-content", "text:illustration-index", "text:object-index", "text:table-index", "text:user-index", "text:alphabetical-index", "text:bibliography":
		if content := n.Child("text:index-body"); content != nil {
			return r.content(content, flow)
		}
	case "text:section", "text:index-body", "text:index-title", "text:numbered-paragraph", "draw:g", "draw:a", "text:list-header", "text:list-item":
		if n.Get("text:display") != "none" {
			return r.content(n, flow)
		}
	case "text:tracked-changes", "text:sequence-decls", "text:variable-decls", "text:user-field-decls", "text:dde-connection-decls", "text:soft-page-break", "office:forms", "table:calculation-settings", "text:alphabetical-index-auto-mark-file":
	default:
		r.l.warnings[OfficeLayoutChanged] = true
	}
	return nil, nil
}

func odtNumberFormat(v string) byte {
	switch v {
	case "I":
		return 1
	case "i":
		return 2
	case "A":
		return 3
	case "a":
		return 4
	}
	return 0
}

func (r *odtReader) listLevel(name string, depth int) *odf.Node {
	list := r.lists[name]
	if list != nil {
		for _, n := range list.Children {
			if n.Get("text:level") == strconv.Itoa(depth) {
				return n
			}
		}
	}
	return &odf.Node{}
}

func (r *odtReader) list(n *odf.Node, flow odtFlow) ([]legacydoc.Block, error) {
	if name := n.Get("text:style-name"); name != "" {
		flow.list = name
	}
	depth := len(flow.levels) + 1
	if depth > 32 {
		return nil, ErrOfficeTooLarge
	}
	baseLevel := r.listLevel(flow.list, depth)
	key := flow.list + "#" + strconv.Itoa(depth)
	counter, _ := strconv.Atoi(baseLevel.Get("text:start-value"))
	counter = max(1, counter)
	if ref := n.Get("text:continue-list"); ref != "" {
		counter = max(1, r.numbering[ref])
	} else if n.Get("text:continue-numbering") == "true" {
		counter = max(1, r.numbering[key])
	}
	var result []legacydoc.Block
	for _, item := range n.Children {
		if item.Name != "text:list-item" && item.Name != "text:list-header" {
			continue
		}
		child := flow
		if item.Name == "text:list-item" {
			if start, err := strconv.Atoi(item.Get("text:start-value")); err == nil {
				counter = start
			}
			if counter < 0 || counter > math.MaxInt32 {
				return nil, ErrOfficeTooLarge
			}
			level := baseLevel
			if override := item.Get("text:style-override"); override != "" {
				level = r.listLevel(override, depth)
			}
			props := level.Child("style:list-level-properties")
			align := props.Child("style:list-level-label-alignment")
			child.listIndent = odf.Points(align.Get("fo:margin-left"), float64(depth)*18)
			child.hanging = odf.Points(align.Get("fo:text-indent"), -18)
			mark := level.Get("text:bullet-char")
			if level.Name == "text:list-level-style-number" {
				mark = strconv.Itoa(counter)
				if kind := odtNumberFormat(level.Get("style:num-format")); kind != 0 && counter > 0 && counter <= 3999 {
					mark = legacydoc.FormatNumber(kind, int64(counter))
				}
			} else {
				// OpenSymbol and Wingdings bullets in Writer use private-use
				// codes, which have no portable meaning in other fonts.
				switch mark {
				case "", "\uf095", "\uf0b7":
					mark = "•"
				case "\uf0a7":
					mark = "▪"
				case "\uf0d8":
					mark = "➢"
				}
			}
			child.levels = append(flow.levels, mark)
			show, _ := strconv.Atoi(level.Get("text:display-levels"))
			start := depth - min(depth, max(1, show))
			child.prefix = mark
			if level.Name == "text:list-level-style-number" {
				child.prefix = level.Get("style:num-prefix") + strings.Join(child.levels[start:], ".") + level.Get("style:num-suffix")
			}
			switch align.Get("text:label-followed-by") {
			case "space":
				child.prefix += " "
			case "nothing":
			default:
				child.prefix += "\t"
			}
			counter++
		}
		blocks, err := r.content(item, child)
		if err != nil {
			return nil, err
		}
		result = append(result, blocks...)
	}
	r.numbering[key] = counter
	if id := n.Get("xml:id"); id != "" {
		r.numbering[id] = counter
	}
	return result, nil
}

// A PDF link must have a destination. Filter anchors after all sections
// have been read, including references to later paragraphs.
func (r *odtReader) resolveBookmarks() {
	anchors := map[string]bool{}
	for _, s := range r.sections {
		if len(s.Columns) > 1 {
			continue
		}
		for _, b := range s.Blocks {
			for _, name := range b.Bookmarks {
				anchors[name] = true
			}
		}
	}
	var visit func([]legacydoc.Block)
	visit = func(blocks []legacydoc.Block) {
		for _, b := range blocks {
			for i, run := range b.FontSizes {
				if name, ok := strings.CutPrefix(run.Link, "#"); ok && !anchors[name] {
					b.FontSizes[i].Link = ""
				}
			}
			for _, cell := range b.Cells {
				visit(cell)
			}
			if len(b.Cells) == 0 {
				for _, note := range b.Notes {
					visit(note.Note.Blocks)
				}
			}
		}
	}
	for _, s := range r.sections {
		visit(s.Blocks)
	}
	for _, s := range r.masters {
		for _, story := range s.Furniture {
			visit(story)
		}
	}
}
