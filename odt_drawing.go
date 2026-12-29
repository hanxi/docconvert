package docconvert

import (
	"bytes"
	"errors"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/odf"
	"github.com/hanxi/docconvert/internal/officeart"
)

func (p *odtParagraph) drawing(n *odf.Node, run legacydoc.FontSizeRun) error {
	props := p.Style(n)
	if props["style:print-content"] == "false" || n.Get("draw:display") == "none" || n.Get("draw:display") == "screen" {
		return nil
	}
	width := odf.Points(n.Get("svg:width"), odf.Points(props["fo:min-width"], 0))
	height := odf.Points(n.Get("svg:height"), odf.Points(props["fo:min-height"], 0))
	if box := n.Child("draw:text-box"); box != nil {
		height = max(height, odf.Points(box.Get("fo:min-height"), 0))
	}
	x, y := odf.Points(n.Get("svg:x"), 0), odf.Points(n.Get("svg:y"), 0)
	var style legacydoc.PictureStyle
	if n.Name == "draw:line" {
		x1, y1 := odf.Points(n.Get("svg:x1"), 0), odf.Points(n.Get("svg:y1"), 0)
		x2, y2 := odf.Points(n.Get("svg:x2"), 0), odf.Points(n.Get("svg:y2"), 0)
		x, y = min(x1, x2), min(y1, y2)
		width, height = max(.5, math.Abs(x2-x1)), max(.5, math.Abs(y2-y1))
		style.FlipH, style.FlipV = x1 > x2, y1 > y2
	}
	if width > 12000 || height > 12000 {
		return ErrOfficeTooLarge
	}
	pic, err := p.frame(n, props, width, height)
	if err != nil {
		return err
	}
	if pic.Empty() {
		p.l.warnings[OfficeLayoutChanged] = true
		for _, tag := range []string{"svg:desc", "svg:title"} {
			if label := n.Child(tag); label != nil {
				return p.write(label.Text(), run)
			}
		}
		return nil
	}
	if width <= 0 || height <= 0 {
		if config, _, e := image.DecodeConfig(bytes.NewReader(pic.Raster)); e == nil {
			if width <= 0 {
				width = float64(config.Width) * .75
			}
			if height <= 0 {
				height = width * float64(config.Height) / float64(config.Width)
			}
		} else {
			width, height = max(width, 72), max(height, 72)
		}
	}
	style.FlipH = style.FlipH || strings.Contains(props["style:mirror"], "horizontal")
	style.FlipV = style.FlipV || strings.Contains(props["style:mirror"], "vertical")
	anchor := n.Get("text:anchor-type")
	if anchor == "as-char" || anchor == "" || p.flow.nested || p.flow.inlineDrawings || anchor == "char" && props["style:wrap"] == "" {
		run.Picture = &legacydoc.InlinePicture{Data: pic, Width: width, Height: height, Style: style}
		return p.write("\ufffc", run)
	}
	// Paragraph and character anchors are relative to the current text line;
	// page anchors are independent of the cursor and the printable area.
	f := legacydoc.FloatingPicture{Image: pic, Style: style, Width: width, Height: height, X: x, Y: y, Header: p.flow.header, HorizontalOrigin: legacydoc.FloatText, VerticalOrigin: legacydoc.FloatText}
	f.Order, _ = strconv.Atoi(n.Get("draw:z-index"))
	switch props["style:horizontal-rel"] {
	case "page":
		f.HorizontalOrigin = legacydoc.FloatPage
	case "page-content":
		f.HorizontalOrigin = legacydoc.FloatMargin
	}
	switch props["style:vertical-rel"] {
	case "page":
		f.VerticalOrigin = legacydoc.FloatPage
	case "page-content":
		f.VerticalOrigin = legacydoc.FloatMargin
	case "":
		if anchor == "page" {
			f.VerticalOrigin = legacydoc.FloatPage
		}
	}
	switch props["style:horizontal-pos"] {
	case "left":
		f.HorizontalAlignment = 1
	case "center":
		f.HorizontalAlignment = 2
	case "right":
		f.HorizontalAlignment = 3
	}
	if f.VerticalOrigin != legacydoc.FloatText {
		switch props["style:vertical-pos"] {
		case "top":
			f.VerticalAlignment = 1
		case "middle":
			f.VerticalAlignment = 2
		case "bottom":
			f.VerticalAlignment = 3
		}
	}
	switch props["style:wrap"] {
	case "none":
		f.WrapTopBottom = true
	case "left":
		f.WrapAround = true
		f.WrapSide = legacydoc.WrapLeftSide
	case "right":
		f.WrapAround = true
		f.WrapSide = legacydoc.WrapRightSide
	case "parallel", "dynamic", "biggest":
		f.WrapAround = true
	case "run-through":
		f.Behind = props["style:run-through"] == "background"
	}
	f.WrapDistances = legacydoc.WrapDistances{Left: odtSide(props, "fo:margin", "left", 0), Right: odtSide(props, "fo:margin", "right", 0), Top: odtSide(props, "fo:margin", "top", 0), Bottom: odtSide(props, "fo:margin", "bottom", 0)}
	p.block.Floating = append(p.block.Floating, f)
	return nil
}

func (r *odtReader) frame(n *odf.Node, style map[string]string, w, h float64) (officeart.Picture, error) {
	if cached, ok := r.pictures[n]; ok {
		return cached, nil
	}
	var pic officeart.Picture
	if n.Child("draw:image") != nil && n.Child("draw:object") == nil && n.Child("draw:text-box") == nil {
		for _, item := range n.Children {
			if item.Name != "draw:image" {
				continue
			}
			raw, err := r.Image(item)
			if errors.Is(err, odf.ErrExternal) {
				r.l.warnings[OfficeExternalImages] = true
				continue
			}
			if err != nil {
				return pic, err
			}
			pic, err = r.l.odfPicture(raw)
			if errors.Is(err, ErrInvalidOfficeImage) {
				continue
			}
			if err != nil {
				return pic, err
			}
			break
		}
	} else {
		// Writer embeds the same artwork as Impress. Paint one bounded form
		// and let the paragraph compositor place it like any other image.
		if r.drawings == nil {
			r.drawings = newODFDrawings(r.Document)
		}
		layer, err := newOfficeLayout(r.l.ctx, r.l.warnings, r.l.font)
		if err != nil {
			return pic, err
		}
		layer.fontData, layer.resolveFont = r.l.fontData, r.l.resolveFont
		if r.l.substituteFonts == nil {
			r.l.substituteFonts = make(map[legacydoc.FontFace]officeFont)
		}
		layer.substituteFonts, layer.documentFaces = r.l.substituteFonts, r.l.documentFaces
		if w <= 0 {
			w = 72
		}
		if h <= 0 {
			h = 72
		}
		layer.width, layer.height = w, h
		if err := layer.page(); err != nil {
			return pic, err
		}
		if err := r.drawings.artwork(layer, n, style, 0, 0, w, h); err != nil {
			return pic, err
		}
		var artwork bytes.Buffer
		if err := layer.write(&artwork); err != nil {
			return pic, err
		}
		pic.Vector = artwork.Bytes()
	}
	r.pictureBytes += len(pic.Raster) + len(pic.Vector)
	if r.pictureBytes > maxExpanded || len(r.pictures) >= 4096 {
		return officeart.Picture{}, ErrOfficeTooLarge
	}
	if r.pictures == nil {
		r.pictures = make(map[*odf.Node]officeart.Picture)
	}
	r.pictures[n] = pic
	return pic, nil
}
