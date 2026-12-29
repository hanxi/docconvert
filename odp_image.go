package docconvert

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"image"
	"image/png"
	"io/fs"
	"math"
	"strings"

	"github.com/hanxi/docconvert/internal/odf"
	"github.com/hanxi/docconvert/internal/officeart"
	"github.com/hanxi/docconvert/internal/slidegeom"
	"github.com/signintech/gopdf"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

func (l *layout) decodeODFImage(data []byte) (localImage, error) {
	pic, err := l.odfPicture(data)
	if err != nil {
		return localImage{}, err
	}
	return decodeOfficePicture(pic)
}

// odfPicture normalizes the image representations used by all three ODF
// document families. A replacement graphic is inert, even for an OLE object.
func (l *layout) odfPicture(data []byte) (officeart.Picture, error) {
	if err := l.ctx.Err(); err != nil {
		return officeart.Picture{}, err
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16000 || cfg.Height > 16000 || cfg.Width > 16_000_000/cfg.Height {
			return officeart.Picture{}, ErrOfficeImageTooLarge
		}
		return officeart.Picture{Raster: data}, nil
	}
	if len(data) <= maxText && bytes.Contains(data[:min(len(data), 4096)], []byte("<svg")) {
		return l.odfSVG(data)
	}
	p, err := officeart.DecodeWindowsMetafile(l.ctx, data, l.fontData)
	if l.ctx.Err() != nil {
		return officeart.Picture{}, l.ctx.Err()
	}
	if err != nil {
		return officeart.Picture{}, ErrInvalidOfficeImage
	}
	return p, nil
}

// Only allow a bounded, self-contained vector image. Reject references that
// could expand recursively. SVG-internal paint servers are resolved locally.
func (l *layout) odfSVG(data []byte) (pic officeart.Picture, err error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	count, depth := 0, 0
	for {
		tok, e := decoder.Token()
		if e != nil {
			return pic, ErrInvalidOfficeImage
		}
		switch n := tok.(type) {
		case xml.StartElement:
			count++
			depth++
			if count > 10000 || depth > 64 {
				return pic, ErrOfficeImageTooLarge
			}
			if count == 1 && n.Name.Local != "svg" {
				return pic, ErrInvalidOfficeImage
			}
			switch n.Name.Local {
			case "use", "image", "script", "foreignObject":
				return pic, ErrInvalidOfficeImage
			}
			for _, a := range n.Attr {
				if a.Name.Local == "href" || len(a.Value) > 128<<10 {
					return pic, ErrInvalidOfficeImage
				}
			}
		case xml.EndElement:
			depth--
		}
		if count != 0 && depth == 0 {
			break
		}
	}
	// oksvg and rasterx can panic on malformed gradients or paths.
	defer func() {
		if recover() != nil {
			pic = officeart.Picture{}
			err = ErrInvalidOfficeImage
		}
	}()
	icon, err := oksvg.ReadIconStream(bytes.NewReader(data[:decoder.InputOffset()]))
	if err != nil || len(icon.SVGPaths) == 0 {
		return pic, ErrInvalidOfficeImage
	}
	width, height := icon.ViewBox.W, icon.ViewBox.H
	if !(width >= .01 && width <= 1e6 && height >= .01 && height <= 1e6) {
		return pic, ErrInvalidOfficeImage
	}
	scale := min(4, 2048/max(width, height))
	w, h := max(1, int(math.Round(width*scale))), max(1, int(math.Round(height*scale)))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	icon.SetTarget(0, 0, float64(w), float64(h))
	pen := rasterx.NewDasher(w, h, rasterx.NewScannerGV(w, h, img, img.Bounds()))
	for _, p := range icon.SVGPaths {
		if err := l.ctx.Err(); err != nil {
			return pic, err
		}
		p.DrawTransformed(pen, 1, icon.Transform)
	}
	var b bytes.Buffer
	err = png.Encode(&b, img)
	return officeart.Picture{Raster: b.Bytes()}, err
}

// ODF cropping distances are physical lengths in the original image.
// Respect declared PNG/JFIF density before applying the frame's own scaling.
func odpImageSize(data []byte, bounds image.Rectangle) (float64, float64) {
	width, height := float64(bounds.Dx()), float64(bounds.Dy())
	fallback := .75 // 96 dpi
	points := func(x, y float64) (float64, float64) {
		if x < 1 || y < 1 || x > 100000 || y > 100000 {
			return width * fallback, height * fallback
		}
		return width * 72 / x, height * 72 / y
	}
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		for b := data[8:]; len(b) >= 12; {
			size := binary.BigEndian.Uint32(b)
			if size > uint32(len(b)-12) || string(b[4:8]) == "IDAT" {
				break
			}
			if string(b[4:8]) == "pHYs" && size == 9 && b[16] == 1 {
				return points(float64(binary.BigEndian.Uint32(b[8:]))*.0254, float64(binary.BigEndian.Uint32(b[12:]))*.0254)
			}
			b = b[12+size:]
		}
	}
	if len(data) >= 18 && bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff, 0xe0}) && string(data[6:11]) == "JFIF\x00" {
		unit := map[byte]float64{1: 1, 2: 2.54}[data[13]]
		return points(float64(binary.BigEndian.Uint16(data[14:]))*unit, float64(binary.BigEndian.Uint16(data[16:]))*unit)
	}
	return width * fallback, height * fallback
}

func (s *odpDeck) picture(l *layout, n *odf.Node, style map[string]string, x, y, w, h float64) (bool, error) {
	if n == nil {
		return false, nil
	}
	data, err := s.Image(n)
	if errors.Is(err, odf.ErrExternal) || errors.Is(err, fs.ErrNotExist) {
		l.warnings[OfficeExternalImages] = true
		return false, nil
	}
	if err != nil {
		return false, err
	}
	s.imageBudget -= len(data)
	if s.imageBudget < 0 {
		return false, ErrOfficeTooLarge
	}
	img, err := l.decodeODFImage(data)
	if errors.Is(err, ErrInvalidOfficeImage) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if img.Image != nil {
		s.pixels -= img.Bounds().Dx() * img.Bounds().Dy()
		if s.pixels < 0 {
			return false, ErrOfficeImageTooLarge
		}
	}
	opacity := min(1, max(0, odpFraction(style["draw:image-opacity"], 1)))
	if style["style:repeat"] == "repeat" && img.Image != nil {
		size := func(key string, base float64) float64 {
			raw := style[key]
			return odf.Points(raw, base*odpFraction(raw, 1))
		}
		tw, th := size("draw:fill-image-width", float64(img.Bounds().Dx())*.75), size("draw:fill-image-height", float64(img.Bounds().Dy())*.75)
		if tw <= 0 || th <= 0 || max(tw, th) > 12000 || math.Ceil(w/tw)*math.Ceil(h/th) > 100000 {
			return false, ErrOfficeTooLarge
		}
		pdf, err := officeart.ImageTilePage(w, h, tw, th, img.Image, opacity)
		if err != nil {
			return false, err
		}
		return true, l.drawImage(localImage{vector: pdf}, x, y, &gopdf.Rect{W: w, H: h})
	}
	if opacity < 1 {
		if err := l.pdf.SetTransparency(gopdf.Transparency{Alpha: opacity, BlendModeType: gopdf.NormalBlendMode}); err != nil {
			return false, err
		}
		defer l.pdf.ClearTransparency()
	}
	var crop slidegeom.Crop
	if v, ok := strings.CutPrefix(style["fo:clip"], "rect("); ok && img.Image != nil {
		if a := odpArgs(strings.TrimSuffix(v, ")")); len(a) == 4 {
			width, height := odpImageSize(data, img.Bounds())
			crop = slidegeom.Crop{Top: odf.Points(a[0], 0) / height, Right: odf.Points(a[1], 0) / width, Bottom: odf.Points(a[2], 0) / height, Left: odf.Points(a[3], 0) / width}
		}
	}
	return true, l.drawOfficePicture(img, crop, x, y, w, h)
}
