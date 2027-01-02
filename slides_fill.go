package docconvert

import (
	"archive/zip"
	"errors"
	"math"

	"github.com/hanxi/docconvert/internal/officeart"
	"github.com/signintech/gopdf"
)

type pptBackground struct {
	Fill *struct {
		pptThemeFill
		Blip *pptBlipFill `xml:"blipFill"`
	} `xml:"bgPr"`
	Ref *pptPaintRef `xml:"bgRef"`
}

type pptBlipFill struct {
	Blip struct {
		ID    string `xml:"embed,attr"`
		Alpha *struct {
			Amount string `xml:"amt,attr"`
		} `xml:"alphaModFix"`
	} `xml:"blip"`
	Crop    pptRelativeRect  `xml:"srcRect"`
	Stretch *pptRelativeRect `xml:"stretch>fillRect"`
	Tile    *struct {
		X string `xml:"sx,attr"`
		Y string `xml:"sy,attr"`
	} `xml:"tile"`
}

func (l *layout) pptBackground(bg *pptBackground, targets map[string]packageTarget, files map[string]*zip.File, theme pptTableThemeContext) error {
	var paint pptTableBackground
	switch {
	case bg.Fill != nil:
		if bg.Fill.Blip != nil {
			return l.drawPPTPicture(*bg.Fill.Blip, targets, files, 0, 0, l.width, l.height, false)
		}
		paint = theme.background(pptTableProperties{Solid: bg.Fill.Solid, Gradient: bg.Fill.Gradient}, nil, l.width, l.height)
	case bg.Ref != nil:
		paint = theme.referencedFill(bg.Ref, l.width, l.height)
	}
	if paint.Gradient != nil {
		return l.drawSlideGradient(paint.Gradient)
	}
	return l.drawPPTTableFill(paint.Solid, 0, 0, l.width, l.height)
}

// DrawingML uses 1-based indices in two separate theme style lists.
func (theme pptTableThemeContext) referencedFill(ref *pptPaintRef, w, h float64) pptTableBackground {
	formats := &theme.Theme.Elements.Formats
	fills, idx := formats.Fills.Entries, ref.Index
	if idx > 1000 {
		fills, idx = formats.Backgrounds.Entries, idx-1000
	}
	if idx <= 0 || idx > len(fills) {
		return pptTableBackground{}
	}
	fill := fills[idx-1]
	placeholder := theme.rgb(ref.pptPaint, pptTableRGB{})
	switch fill.XMLName.Local {
	case "solidFill":
		return pptTableBackground{Solid: theme.rgb(fill.pptPaint, placeholder)}
	case "gradFill":
		return pptTableBackground{Gradient: theme.gradient(&fill.pptTableGradient, placeholder, w, h)}
	}
	return pptTableBackground{}
}

func (l *layout) drawPPTPicture(src pptBlipFill, targets map[string]packageTarget, files map[string]*zip.File, x, y, w, h float64, grouped bool) error {
	file := files[targets[src.Blip.ID].path]
	if file == nil {
		l.warnings[OfficeExternalImages] = true
		return nil
	}
	data, err := readFile(l.ctx, file, 32<<20)
	if err != nil {
		return err
	}
	img, err := decodeLocalImage(data)
	if errors.Is(err, ErrInvalidOfficeImage) {
		pic, metaErr := officeart.DecodeWindowsMetafile(l.ctx, data, l.fontData)
		if metaErr == nil {
			img, err = decodeOfficePicture(pic)
		} else if l.ctx.Err() != nil {
			return l.ctx.Err()
		} else if !grouped {
			// A preview may be in an unsupported format. Never activate the
			// embedded object or access an external URI to obtain a preview.
			l.warnings[OfficeLayoutChanged] = true
			return nil
		}
	}
	if err != nil {
		return err
	}
	opacity := 1.0
	if src.Blip.Alpha != nil {
		if value, ok := pptPercentage(src.Blip.Alpha.Amount); ok {
			opacity = max(0, min(1, value))
			if opacity == 0 {
				return nil
			}
		}
	}
	if src.Tile != nil && img.Image != nil {
		sx, sy := 1.0, 1.0
		if value, ok := pptPercentage(src.Tile.X); ok {
			sx = value
		}
		if value, ok := pptPercentage(src.Tile.Y); ok {
			sy = value
		}
		tw, th := float64(img.Bounds().Dx())*.75*sx, float64(img.Bounds().Dy())*.75*sy
		if !(tw > 0 && th > 0 && max(tw, th) <= 12000) || math.Ceil(w/tw)*math.Ceil(h/th) > 100_000 {
			return ErrInvalidOfficeDocument
		}
		page, err := officeart.ImageTilePage(w, h, tw, th, img.Image, opacity)
		if err != nil {
			return err
		}
		return l.drawImage(localImage{vector: page}, x, y, &gopdf.Rect{W: w, H: h})
	}
	if opacity < 1 {
		if err := l.pdf.SetTransparency(gopdf.Transparency{Alpha: opacity, BlendModeType: gopdf.NormalBlendMode}); err != nil {
			return err
		}
		defer l.pdf.ClearTransparency()
	}
	crop, err := src.Crop.fractions()
	if err != nil {
		return err
	}
	if src.Stretch != nil && *src.Stretch != (pptRelativeRect{}) {
		inset, err := src.Stretch.fractions()
		if err != nil {
			return err
		}
		l.pdf.SaveGraphicsState()
		defer l.pdf.RestoreGraphicsState()
		l.pdf.ClipPolygon([]gopdf.Point{{X: x, Y: y}, {X: x + w, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}})
		x, y = x+inset.Left*w, y+inset.Top*h
		w, h = w*(1-inset.Left-inset.Right), h*(1-inset.Top-inset.Bottom)
		if !(w > 0 && h > 0 && w <= 120000 && h <= 120000 && x >= -120000 && x <= 120000 && y >= -120000 && y <= 120000) {
			return ErrInvalidOfficeDocument
		}
	}
	return l.drawOfficePicture(img, crop, x, y, w, h)
}

func (l *layout) pptShapeFill(shape pptShape, targets map[string]packageTarget, files map[string]*zip.File, x, y, w, h float64, theme pptTableThemeContext) error {
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	switch shape.Geometry.Form {
	case "rect", "":
	case "ellipse":
		l.pdf.ClipPolygon(slideEllipsePoints(x, y, w, h))
	default:
		points := pptPolygon(shape.Geometry.Form, x, y, w, h, shape.Geometry.Guides...)
		if len(points) == 0 {
			return nil
		}
		l.pdf.ClipPolygon(points)
	}
	if shape.PictureFill != nil {
		return l.drawPPTPicture(*shape.PictureFill, targets, files, x, y, w, h, false)
	}
	if gradient := theme.gradient(shape.Gradient, pptTableRGB{}, w, h); gradient != nil {
		return l.drawLinearFill(gradient, x, y, w, h)
	}
	return nil
}
