package docconvert

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image/png"
	"math"
	"testing"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestPPTXGroupLocalCoordinates(t *testing.T) {
	root := pptPlacement{points: slidegeom.Translate(0, 0), sx: 1, sy: 1, units: emuPerPoint}
	for _, unit := range []int64{8, 20, emuPerPoint} {
		// Nonzero origins, resized parent and a nested group with its own origin.
		p, err := root.group(pptTransform{
			Offset:      pointEMU{30 * emuPerPoint, 40 * emuPerPoint},
			Extent:      sizeEMU{150 * emuPerPoint, 80 * emuPerPoint},
			ChildOffset: pointEMU{10 * unit, 20 * unit},
			ChildExtent: sizeEMU{120 * unit, 80 * unit},
		})
		if err != nil || p.units != float64(unit) {
			t.Fatalf("units %d: %+v %v", unit, p, err)
		}
		p, err = p.group(pptTransform{
			Offset:      pointEMU{30 * unit, 30 * unit},
			Extent:      sizeEMU{40 * unit, 40 * unit},
			ChildOffset: pointEMU{100 * unit, 120 * unit},
			ChildExtent: sizeEMU{40 * unit, 40 * unit},
		})
		if err != nil {
			t.Fatal(err)
		}
		child := pptTransform{
			Offset: pointEMU{100 * unit, 120 * unit},
			Extent: sizeEMU{20 * unit, 10 * unit},
		}
		box := p.box(child)
		b := p.shapeMatrix(box, child).Bounds(box.W, box.H)
		if box.W != 20 || box.H != 10 || math.Abs(b.X-55) > 1e-6 || math.Abs(b.Y-50) > 1e-6 || math.Abs(b.W-25) > 1e-6 || math.Abs(b.H-10) > 1e-6 {
			t.Fatalf("units %d: box=%+v, bounds=%+v", unit, box, b)
		}
	}
	// One small axis is not sufficient evidence of a unit change.
	if root.childUnits(slidegeom.Rect{W: 100, H: 80}, sizeEMU{800, 80 * emuPerPoint}) != emuPerPoint {
		t.Fatal("misclassified anisotropic EMU scale")
	}
	if _, err := root.group(pptTransform{ChildExtent: sizeEMU{-1, 1}}); err == nil {
		t.Fatal("accepted negative extent")
	}
}

func TestPPTXGroupedArrowAndSymbolRuns(t *testing.T) {
	var shape pptShape
	err := xml.Unmarshal([]byte(`<sp><spPr><prstGeom prst="downArrow"><avLst><gd name="adj1" fmla="val 50000"/><gd name="adj2" fmla="val 30000"/></avLst></prstGeom></spPr><txBody><p><r><rPr><sym typeface="Wingdings 3"/></rPr><t>&#xf022; A</t></r><r><rPr><sym typeface="Wingdings 2"/></rPr><t>&#xf0d0;</t></r><r><t>&#xf022;</t></r></p></txBody></sp>`), &shape)
	if err != nil {
		t.Fatal(err)
	}
	shape.resolveText(1)
	if got, _ := shape.Lines[0].text(); got != "→ A×\uf022" {
		t.Fatalf("symbol runs: %q", got)
	}
	points := pptPolygon(shape.Geometry.Form, 10, 20, 40, 100, shape.Geometry.Guides...)
	if len(points) != 7 || points[0].X != 20 || points[1].Y != 108 || points[3].X != 30 || points[3].Y != 120 {
		t.Fatalf("arrow: %+v", points)
	}
}

func TestPPTXSubscriptFallback(t *testing.T) {
	warnings := map[OfficeWarning]bool{}
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), warnings)
	if err != nil {
		t.Fatal(err)
	}
	var b wordRunBuilder
	if err := l.appendPPTText(&b, "H₂O", "H₂O", 0, 20, legacydoc.DefaultFont); err != nil {
		t.Fatal(err)
	}
	if warnings[OfficeMissingGlyphs] {
		t.Fatal("subscript replaced with a square")
	}
	if b.body.String() == "H₂O" {
		return
	}
	if b.body.String() != "H2O" || len(b.runs) != 3 || b.runs[1].rise >= 0 || b.runs[1].size >= 20 || b.runs[2].rise != 0 {
		t.Fatalf("invalid subscript: %q %+v", b.body.String(), b.runs)
	}
}

// A thick outline in an eighth-point group used to inflate the PDF form
// beyond its safety limit. Verify that the actual drawing lands on the slide.
func TestPPTXSmallUnitGroupRendering(t *testing.T) {
	const name = "ppt/slides/slide1.xml"
	input := officeTestArchive(t, map[string]string{name: `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
 <p:cSld><p:spTree><p:grpSp><p:grpSpPr><a:xfrm>
 <a:off x="1270000" y="1270000"/><a:ext cx="1270000" cy="1270000"/>
 <a:chOff x="2000" y="3000"/><a:chExt cx="800" cy="800"/>
 </a:xfrm></p:grpSpPr><p:sp><p:spPr>
 <a:xfrm><a:off x="2000" y="3000"/><a:ext cx="800" cy="800"/></a:xfrm>
 <a:prstGeom prst="downArrow"/><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill>
 <a:ln w="203200"><a:solidFill><a:srgbClr val="000000"/></a:solidFill></a:ln>
 </p:spPr></p:sp></p:grpSp></p:spTree></p:cSld></p:sld>`})
	z, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, map[OfficeWarning]bool{})
	if err != nil {
		t.Fatal(err)
	}
	if err = l.pptSlide(map[string]*zip.File{name: z.File[0]}, name, false, nil, pptTableStyleList{}, 1); err != nil {
		t.Fatal(err)
	}
	var out, preview bytes.Buffer
	if err = l.write(&out); err != nil {
		t.Fatal(err)
	}
	if _, err = RenderPDFPagePNG(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()), &preview, 1, 72); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&preview)
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(150, 125).RGBA()
	if r < 0xf000 || g > 0x1000 || b > 0x1000 {
		t.Fatal("missing red arrow shaft")
	}
}
