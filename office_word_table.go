package docconvert

import (
	"math"

	"github.com/signintech/gopdf"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/slidegeom"
)

const wordItemFontSize = 10.0
const wordItemLineHeight = 13.5

type wordItem struct {
	text, alignment string
	image           localImage
	style           legacydoc.PictureStyle
	placement       wordPicturePlacement
	width, height   float64
	before, after   float64
	fontSize        float64
	runLine         *wordRunLine
	row             *wordRow
	rule            legacydoc.ParagraphRule
	ruleLeftIndent  float64
	ruleRightIndent float64
	ruleBelowText   bool
}

type wordCell struct {
	style         *legacydoc.CellStyle
	contentHeight float64
	x, width      float64
	items         []wordItem
}

type wordRow struct {
	padding float64
	clip    bool
	cells   []wordCell
	height  float64
}

func (l *layout) measureWordBlock(block legacydoc.Block, width float64, replaceField func(string) (string, error)) ([]wordItem, float64, error) {
	if len(block.Cells) > 0 {
		row, err := l.prepareWordRow(block, width, replaceField)
		if err != nil {
			return nil, 0, err
		}
		return []wordItem{{row: &row, height: row.height}}, row.height, nil
	}
	if !block.Image.Empty() {
		img, err := decodeOfficePicture(block.Image)
		if err != nil {
			return nil, 0, err
		}
		placement, err := measureWordPicture(block, width, math.Inf(1))
		if err != nil {
			return nil, 0, err
		}
		return []wordItem{{
			alignment: block.Alignment, image: img, style: block.ImageStyle, placement: placement,
			width: placement.box.W, height: placement.box.H,
		}}, placement.box.H, nil
	}
	if len(block.FontSizes) != 0 || block.DefaultTab > 0 {
		text, err := l.prepareWordRuns(block, wordItemFontSize, replaceField)
		if err != nil {
			return nil, 0, err
		}
		lines, err := l.wordRunLines(text, width)
		if err != nil {
			return nil, 0, err
		}
		items := make([]wordItem, 0, len(lines))
		var total float64
		for i := range lines {
			line := &lines[i]
			height := block.LineHeight(line.size, 1.35)
			if line.pictureHeight > 0 {
				height = max(height, line.bodyHeight(block))
			}
			items = append(items, wordItem{alignment: block.Alignment, width: line.width, height: height, runLine: line})
			total += height
		}
		return items, total, nil
	}
	text := block.Text
	if replaceField != nil {
		var err error
		text, err = replaceField(text)
		if err != nil {
			return nil, 0, err
		}
	}
	size, height := wordItemFontSize, wordItemLineHeight
	if block.FontSize > 0 {
		size = block.FontSize
		height = block.LineHeight(size, 1.35)
	}
	lines, err := l.lines(text, size, width)
	if err != nil {
		return nil, 0, err
	}
	items := make([]wordItem, 0, len(lines))
	for _, line := range lines {
		w, err := l.pdf.MeasureTextWidth(line)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, wordItem{text: line, alignment: block.Alignment, width: w, height: height, fontSize: size})
	}
	return items, float64(len(items)) * height, nil
}

func (l *layout) measureSpacedWordBlock(blocks []legacydoc.Block, index int, width float64, replaceField func(string) (string, error)) ([]wordItem, float64, error) {
	items, height, err := l.measureWordBlock(blocks[index], width, replaceField)
	if err != nil || len(items) == 0 {
		return items, height, err
	}
	block := blocks[index]
	if block.TopRule.Width != 0 {
		top := wordItem{rule: block.TopRule, height: block.TopRule.Width + block.TopRule.Gap,
			ruleLeftIndent: block.LeftIndent, ruleRightIndent: block.RightIndent}
		items = append([]wordItem{top}, items...)
		height += top.height
	}
	if block.BottomRule.Width != 0 {
		bottom := wordItem{rule: block.BottomRule, height: block.BottomRule.Width + block.BottomRule.Gap,
			ruleLeftIndent: block.LeftIndent, ruleRightIndent: block.RightIndent, ruleBelowText: true}
		items = append(items, bottom)
		height += bottom.height
	}
	before, after := wordSpaceBefore(blocks, index), block.AfterSpacing
	items[0].before = before
	items[len(items)-1].after = after
	return items, height + before + after, nil
}

func (l *layout) drawWordItems(items []wordItem, left, y, width float64) (float64, error) {
	for _, item := range items {
		y += item.before
		x := left
		if item.alignment == "center" {
			x += max(0, (width-item.width)/2)
		} else if item.alignment == "right" {
			x += max(0, width-item.width)
		}
		if item.rule.Width != 0 {
			l.drawWordRule(item.rule, left, y, width, item.ruleLeftIndent, item.ruleRightIndent, item.ruleBelowText)
		} else if item.row != nil {
			if err := l.drawWordRow(*item.row, x, y); err != nil {
				return 0, err
			}
		} else if item.image.Image != nil || len(item.image.vector) != 0 {
			m := slidegeom.Translate(x, y).Then(item.placement.transform)
			if err := l.drawWordPicture(item.image, item.style, m, item.placement.frame.W, item.placement.frame.H); err != nil {
				return 0, err
			}
		} else if item.runLine != nil {
			if err := l.drawWordRunLine(*item.runLine, left, y, width, item.height, item.alignment); err != nil {
				return 0, err
			}
		} else {
			if err := l.setFont(item.fontSize); err != nil {
				return 0, err
			}
			if err := l.line(item.text, x, y, item.height); err != nil {
				return 0, err
			}
		}
		y += item.height + item.after
	}
	return y, nil
}

const wordTableBorder = .5

func (l *layout) prepareWordRow(block legacydoc.Block, available float64, replaceField func(string) (string, error)) (wordRow, error) {
	edges := block.CellEdges
	// Word measures the table origin to the text inset. Its border
	// can extend into the page margin by half a cell gap.
	gap := max(0, block.CellPadding)
	indent := max(-min(gap, l.left), float64(edges[0])/20)
	width := float64(edges[len(edges)-1]-edges[0]) / 20
	scale := min(1, (available+min(gap, l.right)-indent)/width)
	if scale < .4 {
		return wordRow{}, legacydoc.ErrUnsupportedLayout
	}
	row := wordRow{cells: make([]wordCell, len(block.Cells)), height: max(0, block.RowHeight), padding: 3}
	if gap > 0 {
		row.padding = gap * scale
	}
	for i, contents := range block.Cells {
		cell := &row.cells[i]
		cell.x = indent + float64(edges[i]-edges[0])*scale/20
		cell.width = float64(edges[i+1]-edges[i]) * scale / 20
		inner := cell.width - 2*row.padding
		if i < len(block.CellStyles) {
			cell.style = &block.CellStyles[i]
			inner = cell.width - cell.style.PaddingLeft - cell.style.PaddingRight
		}
		if inner <= 0 {
			return wordRow{}, legacydoc.ErrUnsupportedLayout
		}
		height := wordTableBorder
		if cell.style != nil {
			height = cell.style.PaddingTop + cell.style.PaddingBottom
			if len(contents) == 0 {
				height += wordItemLineHeight
			}
		}
		for j := range contents {
			items, itemHeight, err := l.measureSpacedWordBlock(contents, j, inner, replaceField)
			if err != nil {
				return wordRow{}, err
			}
			cell.items = append(cell.items, items...)
			height += itemHeight
		}
		cell.contentHeight = height
		row.height = max(row.height, height)
	}
	if block.RowHeight < 0 {
		row.clip = row.height > -block.RowHeight
		row.height = -block.RowHeight
	}
	return row, nil
}

func (l *layout) drawWordRow(row wordRow, left, y float64) error {
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.pdf.SetLineWidth(wordTableBorder)
	l.pdf.SetStrokeColor(0, 0, 0)
	for _, cell := range row.cells {
		x := left + cell.x
		inset, leftPadding, rightPadding := wordTableBorder/2, row.padding, row.padding
		if style := cell.style; style != nil {
			l.drawWordCellStyle(*style, x, y, cell.width, row.height)
			inset, leftPadding, rightPadding = style.PaddingTop, style.PaddingLeft, style.PaddingRight
			extra := max(0, row.height-cell.contentHeight)
			switch style.Vertical {
			case "middle":
				inset += extra / 2
			case "bottom":
				inset += extra
			}
		} else {
			l.pdf.RectFromUpperLeft(x, y, cell.width, row.height)
		}
		if row.clip {
			l.pdf.SaveGraphicsState()
			l.pdf.ClipPolygon([]gopdf.Point{{X: x, Y: y}, {X: x + cell.width, Y: y}, {X: x + cell.width, Y: y + row.height}, {X: x, Y: y + row.height}})
		}
		_, err := l.drawWordItems(cell.items, x+leftPadding, y+inset, cell.width-leftPadding-rightPadding)
		if row.clip {
			l.pdf.RestoreGraphicsState()
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (n *wordNoteLayout) drawWordBodyRow(block legacydoc.Block) error {
	l := n.layout
	row, err := l.prepareWordRow(block, l.width-l.left-l.right, nil)
	if err != nil {
		return err
	}
	if row.height > l.height-l.top-l.bottom {
		if len(block.CellStyles) == 0 || row.clip || len(block.Notes) > 0 {
			return legacydoc.ErrUnsupportedLayout
		}
		return l.splitWordRow(row, block.RepeatRows)
	}
	if len(block.RepeatRows) > 0 && l.y+row.height+l.pageNoteHeight > l.height-l.bottom {
		if err := l.continueWordTable(block.RepeatRows, row.height); err != nil {
			return err
		}
	}
	// Reserve the entire row and its footnotes together. Citation marks
	// already participate in the cell's line wrapping and measurement.
	var markers []wordNoteMarker
	for _, ref := range block.Notes {
		markers = append(markers, wordNoteMarker{wordNote: wordNote{note: ref.Note, label: ref.Note.Symbol}})
	}
	if err := n.reserveLine(row.height, markers); err != nil {
		return err
	}
	if err := l.drawWordRow(row, l.left, l.y); err != nil {
		return err
	}
	l.y += row.height
	return nil
}

func (l *layout) drawWordCellStyle(style legacydoc.CellStyle, x, y, w, h float64) {
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	if c := style.Background; c.A != 0 {
		l.pdf.SetFillColor(c.R, c.G, c.B)
		l.pdf.RectFromUpperLeftWithStyle(x, y, w, h, "F")
	}
	border := func(rule legacydoc.ParagraphRule, x1, y1, x2, y2 float64) {
		if rule.Width == 0 {
			return
		}
		l.pdf.SetLineWidth(rule.Width)
		l.pdf.SetStrokeColor(uint8(rule.RGB>>16), uint8(rule.RGB>>8), uint8(rule.RGB))
		l.pdf.Line(x1, y1, x2, y2)
	}
	border(style.Left, x, y, x, y+h)
	border(style.Top, x, y, x+w, y)
	border(style.Right, x+w, y, x+w, y+h)
	border(style.Bottom, x, y+h, x+w, y+h)
}

// Re-measure headings at the current page width. A heading too tall to
// share the page with any body content must not create an infinite loop.
func (l *layout) continueWordTable(headings []legacydoc.Block, reserve float64) error {
	if err := l.page(); err != nil {
		return err
	}
	var rows []wordRow
	room := l.height - l.bottom - l.y - l.pageNoteHeight - reserve
	for _, heading := range headings {
		row, err := l.prepareWordRow(heading, l.width-l.left-l.right, nil)
		if err != nil {
			return err
		}
		if row.height > room {
			l.warnings[OfficeLayoutChanged] = true
			return nil
		}
		room -= row.height
		rows = append(rows, row)
	}
	for _, row := range rows {
		if err := l.drawWordRow(row, l.left, l.y); err != nil {
			return err
		}
		l.y += row.height
	}
	return nil
}

// Break an oversized, auto-height row between measured items. Each cell
// consumes its own lines, so shorter cells need not repeat on later pages.
func (l *layout) splitWordRow(row wordRow, headings []legacydoc.Block) error {
	for {
		room := l.height - l.bottom - l.y - l.pageNoteHeight
		part := wordRow{cells: make([]wordCell, len(row.cells))}
		var pending bool
		var first float64
		for i := range row.cells {
			src := &row.cells[i]
			dst := &part.cells[i]
			*dst = *src
			height := src.style.PaddingTop + src.style.PaddingBottom
			count := 0
			for _, item := range src.items {
				advance := item.height + item.before + item.after
				if height+advance > room {
					first = max(first, src.style.PaddingTop+src.style.PaddingBottom+advance)
					pending = true
					break
				}
				height += advance
				count++
			}
			dst.items = src.items[:count]
			src.items = src.items[count:]
			dst.contentHeight = height
			if count > 0 {
				part.height = max(part.height, height)
			}
		}
		if part.height > 0 {
			if err := l.drawWordRow(part, l.left, l.y); err != nil {
				return err
			}
			l.y += part.height
		} else if !pending || l.y == l.top {
			return legacydoc.ErrUnsupportedLayout
		}
		if !pending {
			return nil
		}
		if first > l.height-l.top-l.bottom {
			return legacydoc.ErrUnsupportedLayout
		}
		if err := l.continueWordTable(headings, first); err != nil {
			return err
		}
	}
}
