package docconvert

import (
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/odf"
)

// MathML is laid out around a common baseline in ems. Scaling the completed
// expression to the object frame keeps fraction rules and script offsets
// proportional and leaves mathematical characters searchable in the PDF.
type mathBox struct {
	w, up, down, x, y float64
	text              string
	size              float64
	rule              bool
	parts             []mathBox
}

func (b *mathBox) place(child mathBox, x, y float64) {
	child.x, child.y = x, y
	b.w = max(b.w, x+child.w)
	b.up = max(b.up, child.up-y)
	b.down = max(b.down, y+child.down)
	b.parts = append(b.parts, child)
}

func (l *layout) drawODFMath(root *odf.Node, x, y, w, h float64) error {
	if err := l.setWordFont(legacydoc.DejaVuSans, 12); err != nil {
		return err
	}
	b, err := l.measureMath(root, 1)
	if err != nil {
		return err
	}
	if b.w <= 0 || b.up+b.down <= 0 {
		return nil
	}
	scale := min(w/b.w, h/(b.up+b.down))
	return l.paintMath(b, x+(w-b.w*scale)/2, y+(h-(b.up+b.down)*scale)/2+b.up*scale, scale)
}

func (l *layout) mathGlyph(value string, size float64) (mathBox, error) {
	text := l.printableOfficeText(value)
	width, err := l.pdf.MeasureTextWidth(text)
	return mathBox{w: width * size / 12, up: .85 * size, down: .22 * size, text: text, size: size}, err
}

func (l *layout) measureMath(n *odf.Node, size float64) (mathBox, error) {
	var b mathBox
	if err := l.ctx.Err(); err != nil {
		return b, err
	}
	switch n.Name {
	case "math:annotation", "math:annotation-xml":
		return b, nil
	case "math:mi", "math:mn", "math:mo", "math:mtext", "math:ms":
		return l.mathGlyph(strings.TrimSpace(n.Text()), size)
	case "math:mspace":
		b.w = mathLength(n.Get("width"), size)
		b.up = mathLength(n.Get("height"), size)
		b.down = mathLength(n.Get("depth"), size)
		return b, nil
	}
	var children []mathBox
	for _, c := range n.Children {
		if c.Name == "" {
			continue
		}
		childSize := size
		switch n.Name {
		case "math:mfrac":
			childSize *= .9
		case "math:msup", "math:msub", "math:msubsup", "math:munder", "math:mover", "math:munderover", "math:mroot":
			if len(children) > 0 {
				childSize *= .7
			}
		}
		child, err := l.measureMath(c, max(.25, childSize))
		if err != nil {
			return b, err
		}
		children = append(children, child)
		if n.Name == "math:semantics" {
			break
		}
	}
	if n.Name == "math:mfenced" {
		return l.fencedMath(n, children, size)
	}
	if len(children) == 0 {
		return b, nil
	}
	a := children[0]
	switch n.Name {
	case "math:mfrac":
		if len(children) == 2 {
			den := children[1]
			w := max(a.w, den.w) + size*.2
			b.place(a, (w-a.w)/2, -.43*size-a.down)
			if odf.Points(strings.TrimSuffix(n.Get("linethickness"), "em"), 1) != 0 {
				b.place(mathBox{w: w, rule: true, size: size}, 0, -.25*size)
			}
			b.place(den, (w-den.w)/2, den.up-.07*size)
			return b, nil
		}
	case "math:msup", "math:msub", "math:msubsup", "math:munder", "math:mover", "math:munderover":
		side := strings.HasPrefix(n.Name, "math:ms")
		w := a.w
		if !side {
			for _, c := range children[1:] {
				w = max(w, c.w)
			}
		}
		b.place(a, (w-a.w)/2, 0)
		for i, c := range children[1:] {
			high := n.Name == "math:msup" || n.Name == "math:mover" || i == 1
			x, y := (w-c.w)/2, a.down+c.up
			if high {
				y = -a.up - c.down
			}
			if side {
				x = a.w
				y = .35 * size
				if high {
					y = -.55 * size
				}
			}
			b.place(c, x, y)
		}
		return b, nil
	case "math:msqrt", "math:mroot":
		if len(children) == 2 && n.Name == "math:mroot" {
			b.place(children[1], 0, -.55*size)
			children = children[:1]
		}
		root, err := l.mathGlyph("√", size)
		if err != nil {
			return b, err
		}
		b.place(root, b.w, 0)
		left := b.w
		for _, c := range children {
			b.place(c, b.w, 0)
		}
		b.place(mathBox{rule: true, size: size, w: b.w - left}, left, -b.up-.05*size)
		return b, nil
	case "math:mtable":
		return mathTable(children, size), nil
	}
	for i, c := range children {
		if i > 0 && n.Name == "math:mtr" {
			b.w += .75 * size
		}
		b.place(c, b.w, 0)
	}
	if n.Name == "math:mphantom" {
		// Preserve the invisible expression's full advance and baseline.
		b.parts = nil
	}
	return b, nil
}

func mathLength(value string, size float64) float64 {
	if strings.HasSuffix(value, "em") || strings.HasSuffix(value, "ex") {
		v, err := strconv.ParseFloat(value[:len(value)-2], 64)
		if err != nil || !(v > 0 && v <= 1e6) {
			return 0
		}
		if strings.HasSuffix(value, "ex") {
			return v * size / 2
		}
		return v * size
	}
	return max(0, odf.Points(value, 0)/12)
}

// A missing attribute uses the MathML default. An explicitly empty
// attribute suppresses that delimiter, including in one-sided systems.
func (l *layout) fencedMath(n *odf.Node, children []mathBox, size float64) (mathBox, error) {
	var b mathBox
	attr := func(name, fallback string) string {
		if text, ok := n.Attr[name]; ok {
			return strings.TrimSpace(text)
		}
		return fallback
	}
	appendGlyph := func(text string) error {
		if text == "" {
			return nil
		}
		g, err := l.mathGlyph(text, size)
		if err == nil {
			b.place(g, b.w, 0)
		}
		return err
	}
	if err := appendGlyph(attr("open", "(")); err != nil {
		return b, err
	}
	seps := []rune(strings.Join(strings.Fields(attr("separators", ",")), ""))
	for i, child := range children {
		if i > 0 && len(seps) != 0 {
			if err := appendGlyph(string(seps[min(i-1, len(seps)-1)])); err != nil {
				return b, err
			}
		}
		b.place(child, b.w, 0)
	}
	err := appendGlyph(attr("close", ")"))
	return b, err
}

func mathTable(rows []mathBox, size float64) mathBox {
	var b mathBox
	var widths []float64
	var total float64
	for _, row := range rows {
		total += row.up + row.down
		for i, cell := range row.parts {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], cell.w)
		}
	}
	// Align every row on the same column centres, including ragged rows.
	colX := make([]float64, len(widths))
	for i, width := range widths {
		if i > 0 {
			b.w += .75 * size
		}
		colX[i] = b.w + width/2
		b.w += width
	}
	y := -(total+float64(len(rows)-1)*size*.2)/2 - .25*size
	for _, row := range rows {
		for i := range row.parts {
			row.parts[i].x = colX[i] - row.parts[i].w/2
		}
		b.place(row, 0, y+row.up)
		y += row.up + row.down + size*.2
	}
	return b
}

func (l *layout) paintMath(b mathBox, x, y, scale float64) error {
	x += b.x * scale
	y += b.y * scale
	if b.rule {
		l.pdf.SetLineWidth(.045 * b.size * scale)
		l.pdf.Line(x, y, x+b.w*scale, y)
	}
	if b.text != "" {
		if err := l.setWordFont(legacydoc.DejaVuSans, b.size*scale); err != nil {
			return err
		}
		l.pdf.SetXY(x, y)
		if err := l.pdf.Text(b.text); err != nil {
			return err
		}
	}
	for _, child := range b.parts {
		if err := l.paintMath(child, x, y, scale); err != nil {
			return err
		}
	}
	return nil
}
