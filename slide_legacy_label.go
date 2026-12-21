package docconvert

import (
	"math"

	"github.com/hanxi/docconvert/internal/legacyppt"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// positionLegacySlideLabel preserves the font size when the nominal line
// boxes overflow a centered, non-wrapping shape but the glyphs can fit.
func (l *layout) positionLegacySlideLabel(box legacyppt.Element, scale, needed float64, lines []legacySlideTextLine) bool {
	style := box.TextBox
	if style == nil || !style.NoWrap || style.Grow || style.FitPlaceholder || style.AllowOverflow || len(lines) == 0 ||
		(style.Anchor != 1 && style.Anchor != 4) {
		return false
	}
	var ink fixed.Rectangle26_6
	singleLine := true
	for _, line := range lines {
		bounds, ok := l.legacySlideLabelInk(line)
		if !ok {
			return false
		}
		singleLine = singleLine && line.y == lines[0].y
		if !bounds.Empty() {
			offset := fixed.Int26_6(math.Round(legacySlideLabelBaseline(line) * 64))
			ink = ink.Union(bounds.Add(fixed.Point26_6{Y: offset}))
		}
	}
	if ink.Empty() || ink.Min.X < 0 || float64(ink.Max.X)/64 > box.Width ||
		float64(ink.Max.Y-ink.Min.Y)/64 > box.Height {
		return false
	}
	top, bottom := float64(ink.Min.Y)/64, float64(ink.Max.Y)/64
	shift := (box.Height - needed) / 2
	if singleLine && len(style.Paragraphs) == 1 {
		shift = (box.Height + (style.Top-style.Bottom)*scale - top - bottom) / 2
	}
	// Keep the recorded spacing between lines, including empty paragraphs.
	// Shift the whole text only as far as needed to keep its ink in the box.
	shift = min(box.Height-bottom, max(-top, shift))
	for i := range lines {
		lines[i].y = legacySlideLabelBaseline(lines[i]) + shift
		lines[i].useBaseline = true
	}
	return true
}

func legacySlideLabelBaseline(line legacySlideTextLine) float64 {
	if line.useBaseline {
		return line.y
	}
	return line.y + line.height*.8
}

func (l *layout) legacySlideLabelInk(line legacySlideTextLine) (fixed.Rectangle26_6, bool) {
	var ink fixed.Rectangle26_6
	face, err := l.officeFontMetrics(line.font)
	if err != nil {
		return ink, false
	}
	var buffer sfnt.Buffer
	size := fixed.Int26_6(math.Round(line.size * 64))
	x := fixed.Int26_6(math.Round(line.x * 64))
	for _, r := range line.text {
		index, err := face.GlyphIndex(&buffer, r)
		if err != nil || index == 0 {
			return ink, false
		}
		bounds, advance, err := face.GlyphBounds(&buffer, index, size, font.HintingNone)
		if err != nil {
			return ink, false
		}
		ink = ink.Union(bounds.Add(fixed.Point26_6{X: x}))
		x += advance
	}
	return ink, true
}

type legacySlideFooters []fixed.Rectangle26_6

// A slide copied from another presentation can retain its own footer
// labels in addition to the current master's live fields. Move a colliding
// label up to the preceding line, keeping the master and artwork fixed.
func (l *layout) separateLegacySlideFooters(box *legacyppt.Element, shift float64, lines []legacySlideTextLine) {
	if len(lines) != 1 || (!box.Inherited && len(l.slideFooters) == 0) || box.TextBox == nil ||
		box.TextBox.FitPlaceholder || box.Style.Filled || box.Style.Stroked || !box.Image.Empty() || len(box.Paths) != 0 {
		return
	}
	tr, line := box.Transform, lines[0]
	if tr.A != 1 || tr.D != 1 || tr.B != 0 || tr.C != 0 || tr.Y+max(box.Height, line.height)+line.height < l.height || box.Height > 2*line.height {
		return
	}
	ink, ok := l.legacySlideLabelInk(line)
	if !ok || ink.Empty() {
		return
	}
	ink = ink.Add(fixed.Point26_6{X: fixed.Int26_6(tr.X * 64), Y: fixed.Int26_6((tr.Y + shift + legacySlideLabelBaseline(line)) * 64)})
	if box.Inherited {
		if len(l.slideFooters) < 64 {
			l.slideFooters = append(l.slideFooters, ink)
		}
		return
	}
	var move fixed.Int26_6
	for _, master := range l.slideFooters {
		if !ink.Intersect(master).Empty() {
			move = max(move, ink.Max.Y-master.Min.Y+fixed.I(2))
		}
	}
	if move > 0 && ink.Min.Y > move {
		box.Transform.Y -= float64(move) / 64
	}
}
