package docconvert

import (
	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/slidegeom"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func (l *layout) drawWordTextBorder(border legacydoc.TextBorder, left, top, right, bottom float64) {
	if right <= left || bottom <= top {
		return
	}
	w := float64(border.Width) / 8
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	c := border.Color
	l.pdf.SetStrokeColor(c.R, c.G, c.B)
	lines := 1
	switch border.Style {
	case 3, 10: // Double or triple line
		lines = 2
		if border.Style == 10 {
			lines = 3
		}
	case 5:
		w = .25
	case 6:
		l.pdf.SetCustomLineType([]float64{w, w}, 0)
	case 7:
		l.pdf.SetCustomLineType([]float64{4 * w, 3 * w}, 0)
	case 8:
		l.pdf.SetCustomLineType([]float64{4 * w, 2 * w, w, 2 * w}, 0)
	case 9:
		l.pdf.SetCustomLineType([]float64{4 * w, 2 * w, w, 2 * w, w, 2 * w}, 0)
	}
	l.pdf.SetLineWidth(w)
	for i := range lines {
		pad := (.5 + 2*float64(i)) * w
		l.pdf.RectFromUpperLeftWithStyle(left-pad, top-pad, right-left+2*pad, bottom-top+2*pad, "D")
	}
}

// Shadows are vector contours. Only the foreground contributes PDF text.
func (l *layout) paintWordFragment(f wordRunFragment, x, baseline float64) error {
	effect := f.effects
	if effect.Shadow || effect.Emboss || effect.Imprint {
		var segments int
		paths, err := l.appendGlyphPaths(nil, &segments, f.text, f.face, f.size, 0, 0, f.spacing)
		if err != nil {
			return err
		}
		offset := max(.4, f.size/14)
		if effect.Imprint {
			offset = -offset
		}
		if effect.Emboss || effect.Imprint {
			light := slidePathStyle{fill: &[3]uint8{255, 255, 255}, nonZeroFill: true}
			if err := l.drawSlidePaths(paths, light, x-offset, baseline-offset, 1, 1); err != nil {
				return err
			}
		}
		dark := slidePathStyle{fill: &[3]uint8{128, 128, 128}, nonZeroFill: true}
		if err := l.drawSlidePaths(paths, dark, x+offset, baseline+offset, 1, 1); err != nil {
			return err
		}
	}
	if effect.Outline {
		return l.drawWordOutline(f, x, baseline)
	}
	l.pdf.SetXY(x, baseline)
	if f.spacing != 0 {
		if err := l.pdf.SetCharSpacing(f.spacing); err != nil {
			return err
		}
		defer l.pdf.SetCharSpacing(0)
	}
	return l.pdf.Text(f.text)
}

// PDF text rendering mode 1 strokes the glyph contours and leaves the
// underlying paper or highlight visible. Isolate Tr in the form XObject.
func (l *layout) drawWordOutline(f wordRunFragment, x, baseline float64) error {
	ascent := f.size * 1.25
	transform := slidegeom.Translate(x, baseline-ascent)
	width := max(.2, f.size/35)
	return l.drawTransformedOfficeShape(transform, max(1, f.advance), ascent+f.size/2, width, func(layer *layout, left, top float64) error {
		if err := layer.setWordFont(f.face, f.size); err != nil {
			return err
		}
		c := f.foreground
		layer.pdf.SetStrokeColor(c.R, c.G, c.B)
		layer.pdf.SetLineWidth(width)
		layer.pdf.SetXY(left, top+ascent)
		if err := layer.pdf.SetCharSpacing(f.spacing); err != nil {
			return err
		}
		return layer.pdf.Text(f.text)
	}, func(types.Dict) (string, string) {
		return "BT 1 Tr ET\n", ""
	})
}
