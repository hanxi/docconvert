package docconvert

import (
	"image/color"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/slidegeom"
)

type wordRunText struct {
	text                                 string
	runs                                 []wordTextRun
	size                                 float64
	atoms                                map[int]int // indivisible note markers, indexed by start offset
	tabs                                 *wordStoryTabs
	leftIndent, firstIndent, rightIndent float64
	defaultBlack                         bool
}

type wordTextStyle struct {
	link                            string
	foreground, highlight           color.NRGBA
	effects                         legacydoc.TextEffects
	underline, strike, doubleStrike bool
	spacing                         float64
}

type wordInlinePicture struct {
	source *legacydoc.InlinePicture
	wordPicturePlacement
}

type wordTextRun struct {
	picture    *wordInlinePicture
	end        int
	size, rise float64
	face       legacydoc.FontFace
	wordTextStyle
	ignoreLineHeight bool
}

type wordRunBuilder struct {
	script    byte
	smallCaps bool
	body      strings.Builder
	runs      []wordTextRun
	wordTextStyle
	ignoreLineHeight bool
}

func (b *wordRunBuilder) useWordStyle(run legacydoc.FontSizeRun) {
	b.wordTextStyle = wordTextStyle{link: run.Link, foreground: run.Foreground, highlight: run.Highlight, underline: run.Underline,
		strike: run.Strike, doubleStrike: run.DoubleStrike, spacing: run.Spacing, effects: run.Effects}
	b.ignoreLineHeight, b.script, b.smallCaps = run.IgnoreLineHeight, run.Script, run.SmallCaps
}

func (b *wordRunBuilder) append(text string, size, rise float64, face legacydoc.FontFace) error {
	if len(text) > maxText-b.body.Len() {
		return ErrOfficeTooLarge
	}
	if text == "" {
		return nil
	}
	switch b.script {
	case 1:
		rise += size * .33
		size *= .65
	case 2:
		rise -= size * .16
		size *= .65
	}
	if b.smallCaps {
		size *= .8
	}
	run := wordTextRun{end: b.body.Len(), size: size, rise: rise, face: face, wordTextStyle: b.wordTextStyle, ignoreLineHeight: b.ignoreLineHeight}
	b.body.WriteString(text)
	if n := len(b.runs); n != 0 && b.runs[n-1] == run {
		b.runs[n-1].end = b.body.Len()
	} else {
		run.end = b.body.Len()
		b.runs = append(b.runs, run)
	}
	return nil
}

func (b *wordRunBuilder) text(size float64) wordRunText {
	return wordRunText{text: b.body.String(), runs: b.runs, size: size}
}

func (text wordRunText) runAt(offset int) int {
	return sort.Search(len(text.runs), func(i int) bool { return text.runs[i].end > offset })
}

func (text wordRunText) paragraphIndent(start int) float64 {
	if start == 0 {
		return text.firstIndent
	}
	return text.leftIndent
}

func (l *layout) fitWordRuns(text wordRunText, line string, start int, width float64) (int, bool, error) {
	width -= text.rightIndent
	if text.tabs != nil && strings.ContainsRune(line, '\t') {
		// Tab fields are positioned using whole-fragment metrics. A field
		// aligned flush right can look too wide to the per-glyph wrap pass.
		resolved, err := l.measureWordTabbedRunLine(text, officeLine{start, start + len(line)})
		if err != nil {
			return 0, false, err
		}
		if resolved.width <= width+.001 {
			return len(line), false, nil
		}
	}
	const reference = 12
	indent := text.paragraphIndent(start)
	index := text.runAt(start)
	return fitOfficeLine(line, width-indent, start, text.atoms, func(offset int, fragment string, r rune, measured float64) (float64, error) {
		for offset >= text.runs[index].end {
			index++
		}
		if pic := text.runs[index].picture; pic != nil {
			return pic.box.W, nil
		}
		if r == '\t' && text.tabs != nil {
			return text.tabs.advance(measured+indent, offset), nil
		}
		if err := l.setWordFont(text.runs[index].face, reference); err != nil {
			return 0, err
		}
		if r == 0 {
			advance, err := l.pdf.MeasureTextWidth(fragment)
			return advance*text.runs[index].size/reference + text.runs[index].spacing*float64(utf8.RuneCountInString(fragment)), err
		}
		advance, err := l.officeGlyphWidth(r)
		return advance*text.runs[index].size/reference + text.runs[index].spacing, err
	})
}

type wordRunFragment struct {
	picture       *wordInlinePicture
	text          string
	size, advance float64
	rise          float64
	face          legacydoc.FontFace
	wordTextStyle
}

type wordRunLine struct {
	pictureHeight float64
	fragments     []wordRunFragment
	width         float64
	size          float64
	rightIndent   float64
	defaultBlack  bool
	fixedBaseline bool
}

// An inline picture sits on the text baseline. Reserve the tallest
// object above the baseline and the ordinary text descent below it.
func (line wordRunLine) bodyHeight(block legacydoc.Block) float64 {
	h := block.LineHeight(line.size, 1.45)
	if line.pictureHeight > 0 {
		for _, frag := range line.fragments {
			if frag.text != "" {
				return max(h, line.pictureHeight+.2*h)
			}
		}
		// A line containing only pictures has no descenders.
		return max(h, line.pictureHeight)
	}
	return h
}

func (l *layout) measureWordRunLine(text wordRunText, span officeLine) (wordRunLine, error) {
	if text.tabs != nil {
		return l.measureWordTabbedRunLine(text, span)
	}
	line := wordRunLine{rightIndent: text.rightIndent, defaultBlack: text.defaultBlack}
	line.indent(text.paragraphIndent(span.start))
	for start, index := span.start, text.runAt(span.start); start < span.end; index++ {
		run := text.runs[index]
		end := min(run.end, span.end)
		if pic := run.picture; pic != nil {
			line.fragments = append(line.fragments, wordRunFragment{picture: pic, advance: pic.box.W})
			line.pictureHeight = max(line.pictureHeight, pic.box.H)
			line.size = max(line.size, run.size)
			line.width += pic.box.W
			start = end
			continue
		}
		fragment := text.text[start:end]
		if err := l.setWordFont(run.face, run.size); err != nil {
			return line, err
		}
		advance, err := l.pdf.MeasureTextWidth(fragment)
		if err != nil {
			return line, err
		}
		advance += run.spacing * float64(utf8.RuneCountInString(fragment))
		line.fragments = append(line.fragments, wordRunFragment{text: fragment, size: run.size, advance: advance, rise: run.rise, face: run.face, wordTextStyle: run.wordTextStyle})
		line.width += advance
		if run.rise == 0 && !run.ignoreLineHeight {
			line.size = max(line.size, run.size)
		}
		start = end
	}
	if line.size == 0 {
		line.size = text.size
	}
	return line, nil
}

func (line *wordRunLine) indent(points float64) {
	if points != 0 {
		line.fragments = append(line.fragments, wordRunFragment{advance: points})
		line.width += points
	}
}

func (l *layout) wordRunSpans(text wordRunText, width float64) ([]officeLine, error) {
	return l.wordRunSpansWithFirstWidth(text, width, width)
}

func (l *layout) wordRunSpansWithFirstWidth(text wordRunText, width, firstWidth float64) ([]officeLine, error) {
	return wrapOfficeLineSpans(l.ctx, text.text, width, firstWidth, func(line string, available float64, start int) (int, int, error) {
		end, _, err := l.fitWordRuns(text, line, start, available)
		return end, end, err
	})
}

func (l *layout) wordRunLines(text wordRunText, width float64) ([]wordRunLine, error) {
	return l.wordRunLinesWithFirstWidth(text, width, width)
}

func (l *layout) wordRunLinesWithFirstWidth(text wordRunText, width, firstWidth float64) ([]wordRunLine, error) {
	spans, err := l.wordRunSpansWithFirstWidth(text, width, firstWidth)
	if err != nil {
		return nil, err
	}
	lines := make([]wordRunLine, 0, len(spans))
	for _, span := range spans {
		line, err := l.measureWordRunLine(text, span)
		if err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// Draw all sizes on one baseline. Uniform lines keep the ordinary Word
// text placement, including inside mixed-size paragraphs.
func (l *layout) drawWordRunLine(line wordRunLine, x, y, width, height float64, align string) error {
	if line.defaultBlack {
		defer l.pdf.SetTextColor(0, 0, 0)
	}
	width -= line.rightIndent
	switch align {
	case "center":
		x += max(0, width-line.width) / 2
	case "right":
		x += max(0, width-line.width)
	}
	lineBaseline := y + max(height*.8, line.pictureHeight)
	var borderLeft, borderTop, borderBottom float64
	for i, fragment := range line.fragments {
		if pic := fragment.picture; pic != nil {
			img, err := decodeOfficePicture(pic.source.Data)
			if err != nil {
				return err
			}
			m := slidegeom.Translate(x, lineBaseline-pic.box.H).Then(pic.transform)
			if err := l.drawWordPicture(img, pic.source.Style, m, pic.frame.W, pic.frame.H); err != nil {
				return err
			}
		}
		if fragment.text == "" {
			x += fragment.advance
			continue
		}
		if err := l.setWordFont(fragment.face, fragment.size); err != nil {
			return err
		}
		if fragment.link != "" && fragment.advance > 0 {
			if anchor, ok := strings.CutPrefix(fragment.link, "#"); ok {
				l.pdf.AddInternalLink(anchor, x, y, fragment.advance, height)
			} else {
				l.pdf.AddExternalLink(fragment.link, x, y, fragment.advance, height)
			}
		}
		if c := fragment.highlight; c.A != 0 && fragment.advance > 0 {
			l.pdf.SaveGraphicsState()
			l.pdf.SetFillColor(c.R, c.G, c.B)
			l.pdf.RectFromUpperLeftWithStyle(x, y, fragment.advance, height, "F")
			l.pdf.RestoreGraphicsState()
		}
		if c := fragment.foreground; c.A != 0 {
			l.pdf.SetTextColor(c.R, c.G, c.B)
		} else if line.defaultBlack {
			l.pdf.SetTextColor(0, 0, 0)
		}
		if fragment.effects == (legacydoc.TextEffects{}) && !line.fixedBaseline && len(line.fragments) == 1 && fragment.rise == 0 && !fragment.underline && !fragment.strike && !fragment.doubleStrike && fragment.spacing == 0 {
			return l.line(fragment.text, x, y, height)
		}
		baseline := lineBaseline - fragment.rise
		if err := l.paintWordFragment(fragment, x, baseline); err != nil {
			return err
		}
		if b := fragment.effects.Border; b.Style != 0 {
			// Consecutive characters with the same border share the outer
			// rectangle, even across font, color and baseline changes.
			top, bottom := baseline-.92*fragment.size, baseline+.23*fragment.size
			if i == 0 || line.fragments[i-1].effects.Border != b {
				borderLeft, borderTop, borderBottom = x, top, bottom
			} else {
				borderTop, borderBottom = min(borderTop, top), max(borderBottom, bottom)
			}
			if i+1 == len(line.fragments) || line.fragments[i+1].effects.Border != b {
				l.drawWordTextBorder(b, borderLeft, borderTop, x+fragment.advance, borderBottom)
			}
		}
		if fragment.underline || fragment.strike || fragment.doubleStrike {
			l.pdf.SaveGraphicsState()
			c := fragment.foreground
			l.pdf.SetStrokeColor(c.R, c.G, c.B)
			l.pdf.SetLineWidth(max(.3, fragment.size/20))
			if fragment.underline {
				bottom := baseline + fragment.size*.1
				l.pdf.Line(x, bottom, x+fragment.advance, bottom)
			}
			middle := baseline - fragment.size*.27
			if fragment.doubleStrike {
				for _, y := range []float64{middle - fragment.size*.06, middle + fragment.size*.06} {
					l.pdf.Line(x, y, x+fragment.advance, y)
				}
			} else if fragment.strike {
				l.pdf.Line(x, middle, x+fragment.advance, middle)
			}
			l.pdf.RestoreGraphicsState()
		}
		x += fragment.advance
	}
	return nil
}
