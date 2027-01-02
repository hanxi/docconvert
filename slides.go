// Adapted from hanxi/pdf-workbench (MIT). See LICENSE-PDF-Workbench.

package docconvert

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/legacyppt"
	"github.com/hanxi/docconvert/internal/slidegeom"

	"github.com/triadmoko/office/pptx"
)

const emuPerPoint = 12700

type pointEMU struct {
	X int64 `xml:"x,attr"`
	Y int64 `xml:"y,attr"`
}

type sizeEMU struct {
	Width  int64 `xml:"cx,attr"`
	Height int64 `xml:"cy,attr"`
}

type pptTransform struct {
	Offset      pointEMU `xml:"off"`
	Extent      sizeEMU  `xml:"ext"`
	ChildOffset pointEMU `xml:"chOff"`
	ChildExtent sizeEMU  `xml:"chExt"`
	Rotate      int32    `xml:"rot,attr"`
	FlipH       bool     `xml:"flipH,attr"`
	FlipV       bool     `xml:"flipV,attr"`
}

type pptRunStyle struct {
	Symbol    pptTypeface `xml:"sym"`
	Latin     pptTypeface `xml:"latin"`
	Underline string      `xml:"u,attr"`
	Hyperlink *struct{}   `xml:"hlinkClick"`
	Caps      string      `xml:"cap,attr"`
	Size      int         `xml:"sz,attr"`
	Bold      *bool       `xml:"b,attr"`
	Italic    *bool       `xml:"i,attr"`
	Fill      pptPaint    `xml:"solidFill"`
}

type pptRun struct {
	FieldType  string `xml:"type,attr"`
	XMLName    xml.Name
	Text       string      `xml:"t"`
	Properties pptRunStyle `xml:"rPr"`
}

type pptParagraph struct {
	Runs  []pptRun          `xml:",any"`
	Style pptParagraphStyle `xml:"pPr"`
	End   pptRunStyle       `xml:"endParaRPr"`
}

type pptShape struct {
	NonVisual struct {
		Hidden bool `xml:"hidden,attr"`
	} `xml:"nvSpPr>cNvPr"`
	PicturePlaceholder *pptPlaceholder   `xml:"nvPicPr>nvPr>ph"`
	Gradient           *pptTableGradient `xml:"spPr>gradFill"`
	PictureFill        *pptBlipFill      `xml:"spPr>blipFill"`
	TextTransform      *pptTransform     `xml:"txXfrm"`
	Transform          *pptTransform     `xml:"spPr>xfrm"`
	Placeholder        *pptPlaceholder   `xml:"nvSpPr>nvPr>ph"`
	ListStyle          pptListStyle      `xml:"txBody>lstStyle"`
	Geometry           struct {
		Form   string     `xml:"prst,attr"`
		Guides []pptGuide `xml:"avLst>gd"`
	} `xml:"spPr>prstGeom"`
	Fill      *pptPaint    `xml:"spPr>solidFill"`
	NoFill    *struct{}    `xml:"spPr>noFill"`
	FillRef   *pptPaintRef `xml:"style>fillRef"`
	StrokeRef *pptPaintRef `xml:"style>lnRef"`
	FontRef   *pptPaint    `xml:"style>fontRef"`
	Stroke    struct {
		Head     pptLineEnd        `xml:"headEnd"`
		Tail     pptLineEnd        `xml:"tailEnd"`
		Gradient *pptTableGradient `xml:"gradFill"`
		Width    int64             `xml:"w,attr"`
		Color    pptPaint          `xml:"solidFill"`
		Hidden   *struct{}         `xml:"noFill"`
	} `xml:"spPr>ln"`
	CustomGeometry *pptCustomGeometry    `xml:"spPr>custGeom"`
	Image          pptBlipFill           `xml:"blipFill"`
	Body           pptTextBodyProperties `xml:"txBody>bodyPr"`
	Lines          []pptParagraph        `xml:"txBody>p"`
}

func (shape *pptShape) resolveText(number int) {
	for i := range shape.Lines {
		paragraph := &shape.Lines[i]
		for j := range paragraph.Runs {
			run := &paragraph.Runs[j]
			if run.XMLName.Local == "fld" && strings.EqualFold(run.FieldType, "slidenum") {
				run.Text = strconv.Itoa(number)
			}
			// Resolve private-use glyphs only for the declared symbol font.
			// Use common Unicode equivalents covered by the fallback fonts.
			switch strings.ToLower(cmp.Or(run.Properties.Symbol.Name, paragraph.Style.Default.Symbol.Name)) {
			case "wingdings 3":
				run.Text = strings.ReplaceAll(run.Text, "\uf022", "→")
			case "wingdings 2":
				run.Text = strings.ReplaceAll(run.Text, "\uf0d0", "×")
			}
			if cmp.Or(run.Properties.Caps, paragraph.Style.Default.Caps) == "all" {
				run.Text = strings.ToUpper(run.Text)
			}
		}
	}
}

type pptRelativeRect struct {
	Left   string `xml:"l,attr"`
	Top    string `xml:"t,attr"`
	Right  string `xml:"r,attr"`
	Bottom string `xml:"b,attr"`
}

func (r pptRelativeRect) fractions() (slidegeom.Crop, error) {
	var crop slidegeom.Crop
	for _, edge := range []struct {
		source string
		target *float64
	}{
		{r.Left, &crop.Left}, {r.Top, &crop.Top}, {r.Right, &crop.Right}, {r.Bottom, &crop.Bottom},
	} {
		if edge.source == "" {
			continue
		}
		value, percent := strings.CutSuffix(edge.source, "%")
		scale := 100000.0
		if percent {
			scale = 100
		}
		n, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return slidegeom.Crop{}, ErrInvalidOfficeDocument
		}
		*edge.target = n / scale
	}
	return crop, nil
}

type relatedParts struct {
	Items []struct {
		ID   string `xml:"Id,attr"`
		Path string `xml:"Target,attr"`
		Mode string `xml:"TargetMode,attr"`
		Type string `xml:"Type,attr"`
	} `xml:"Relationship"`
}

type packageTarget struct {
	path string
	kind string
}

func packageRelationships(ctx context.Context, files map[string]*zip.File, source string) (map[string]packageTarget, error) {
	name := path.Join(path.Dir(source), "_rels", path.Base(source)+".rels")
	part, err := findArchivePart(files, name)
	if err != nil {
		return nil, err
	}
	if part == nil {
		return nil, nil
	}
	data, err := readFile(ctx, part, maxText)
	if err != nil {
		return nil, err
	}
	var rels relatedParts
	if err := xml.Unmarshal(data, &rels); err != nil {
		return nil, err
	}
	targets := make(map[string]packageTarget, len(rels.Items))
	for _, rel := range rels.Items {
		if strings.EqualFold(rel.Mode, "external") {
			continue
		}
		target, ok := archivePath(source, rel.Path)
		if abs, found := strings.CutPrefix(rel.Path, "/"); found && filepathInArchive(abs) {
			target, ok = abs, true
		}
		if ok {
			targets[rel.ID] = packageTarget{path: target, kind: rel.Type}
		}
	}
	return targets, nil
}

func relatedID(attrs []xml.Attr) string {
	for _, attr := range attrs {
		if attr.Name.Local == "id" && strings.HasSuffix(attr.Name.Space, "/relationships") {
			return attr.Value
		}
	}
	return ""
}

func (c *OfficeConverter) renderPPTX(ctx context.Context, src io.ReaderAt, size int64, files map[string]*zip.File, dst io.Writer, warnings map[OfficeWarning]bool) error {
	presentation, err := pptx.Open(src, size)
	if err != nil {
		return err
	}
	main := strings.TrimPrefix(presentation.MainPart(), "/")
	data, err := readFile(ctx, files[main], maxText)
	if err != nil {
		return err
	}
	var deck struct {
		FirstSlide *int32  `xml:"firstSlideNum,attr"`
		Size       sizeEMU `xml:"sldSz"`
		Slides     []struct {
			Attributes []xml.Attr `xml:",any,attr"`
		} `xml:"sldIdLst>sldId"`
	}
	if err := xml.Unmarshal(data, &deck); err != nil || len(deck.Slides) == 0 {
		return ErrInvalidOfficeDocument
	}
	if len(deck.Slides) > maxPages {
		return ErrOfficeTooLarge
	}
	targets, err := packageRelationships(ctx, files, main)
	if err != nil {
		return err
	}
	styleName, err := pptRelationshipPart(targets, "tableStyles")
	if err != nil {
		return err
	}
	var tableStyles pptTableStyleList
	if err := readPPTPart(ctx, files, styleName, &tableStyles); err != nil {
		return err
	}
	printHidden := false
	foundProperties := false
	for _, target := range targets {
		switch target.kind {
		case "http://schemas.openxmlformats.org/officeDocument/2006/relationships/presProps",
			"http://purl.oclc.org/ooxml/officeDocument/relationships/presProps":
			if foundProperties {
				return fmt.Errorf("%w: multiple presentation properties parts", ErrInvalidOfficeDocument)
			}
			foundProperties = true
			data, err := readFile(ctx, files[target.path], maxText)
			if err != nil {
				return err
			}
			var properties struct {
				Print struct {
					HiddenSlides bool `xml:"hiddenSlides,attr"`
				} `xml:"prnPr"`
			}
			if err := xml.Unmarshal(data, &properties); err != nil {
				return err
			}
			printHidden = properties.Print.HiddenSlides
		}
	}
	l, err := c.newLayout(ctx, warnings)
	if err != nil {
		return err
	}
	l.width, l.height = float64(deck.Size.Width)/emuPerPoint, float64(deck.Size.Height)/emuPerPoint
	if l.width < 36 || l.width > 3000 || l.height < 36 || l.height > 3000 {
		return ErrInvalidOfficeDocument
	}
	warnings[OfficeLayoutChanged] = true
	first := 1
	if deck.FirstSlide != nil {
		first = int(*deck.FirstSlide)
	}
	for i, item := range deck.Slides {
		name := targets[relatedID(item.Attributes)].path
		if err := l.pptSlide(files, name, printHidden, targets, tableStyles, first+i); err != nil {
			return fmt.Errorf("slide %d: %w", i+1, err)
		}
	}
	if l.pdf.GetNumberOfPages() == 0 {
		return fmt.Errorf("%w: presentation contains no printable slides", ErrInvalidOfficeDocument)
	}
	return l.write(dst)
}

func (l *layout) pptSlide(files map[string]*zip.File, name string, printHidden bool, deck map[string]packageTarget, styles pptTableStyleList, number int) error {
	defer func() { l.pptPictures = nil }()
	content, err := readFile(l.ctx, files[name], 16<<20)
	if err != nil {
		return err
	}
	// Decode the shape tree separately to preserve mixed shape and image order.
	var slide struct {
		ColorMap *pptTableColorMap `xml:"clrMapOvr>overrideClrMapping"`
		Show     *bool             `xml:"show,attr"`
		pptLayer
	}
	if err := xml.Unmarshal(content, &slide); err != nil {
		return err
	}
	if !printHidden && slide.Show != nil && !*slide.Show {
		return nil
	}
	targets, err := packageRelationships(l.ctx, files, name)
	if err != nil {
		return err
	}
	if err := l.page(); err != nil {
		return err
	}
	slide.targets = targets
	design, err := loadPPTPlaceholderStyles(l.ctx, files, targets)
	if err != nil {
		return err
	}
	theme, err := design.loadTheme(l.ctx, files, deck, slide.ColorMap)
	if err != nil {
		return err
	}
	page := pptPage{files: files, styles: styles, design: &design, theme: theme, number: number, chartBudget: maxCells}
	// A slide may hide master artwork while still using its background.
	for _, layer := range []*pptLayer{&slide.pptLayer, &design.layoutLayer, &design.masterLayer} {
		if layer.Background != nil {
			if err := l.pptBackground(layer.Background, layer.targets, files, theme); err != nil {
				return err
			}
			break
		}
	}
	if (slide.ShowMaster == nil || *slide.ShowMaster) && (design.layoutLayer.ShowMaster == nil || *design.layoutLayer.ShowMaster) {
		if err := l.pptLayer(&page, &design.masterLayer, true); err != nil {
			return err
		}
	}
	if err := l.pptLayer(&page, &design.layoutLayer, true); err != nil {
		return err
	}
	return l.pptLayer(&page, &slide.pptLayer, false)
}

// The three layers share a single budget and theme, but their relationship
// IDs and fallback positions are scoped to the part being painted.
type pptPage struct {
	files                      map[string]*zip.File
	styles                     pptTableStyleList
	design                     *pptPlaceholderStyles
	theme                      pptTableThemeContext
	number, count, chartBudget int
}

func (l *layout) pptLayer(page *pptPage, layer *pptLayer, inherited bool) error {
	if len(layer.Tree.Body) == 0 {
		return nil
	}
	decoder := xml.NewDecoder(bytes.NewReader(layer.Tree.Body))
	fallbackY := l.height * .09
	return l.pptShapes(decoder, page, layer.targets, &fallbackY, 0, pptPlacement{
		points: slidegeom.Translate(0, 0), sx: 1, sy: 1, units: emuPerPoint,
	}, inherited)
}

type pptPlacement struct {
	units           float64 // coordinate units per point in this group
	points          slidegeom.Matrix
	sx, sy, degrees float64
	flipH, flipV    bool
}

func (p pptPlacement) box(t pptTransform) slidegeom.Rect {
	return slidegeom.Rect{
		X: float64(t.Offset.X) / p.units, Y: float64(t.Offset.Y) / p.units,
		W: float64(t.Extent.Width) / p.units, H: float64(t.Extent.Height) / p.units,
	}
}

// WPS sometimes stores both the child rectangle and all its members in
// eighths of a point or twips. Treating those as EMU scales the stroke,
// text and form padding by hundreds of times. Require agreement on both
// axes, allowing resized groups. The residual scale still maps the exact
// child rectangle onto the parent, including nonuniform resizing.
func (p pptPlacement) childUnits(box slidegeom.Rect, child sizeEMU) float64 {
	if child.Width == 0 || child.Height == 0 || box.W == 0 || box.H == 0 {
		return p.units
	}
	x, y := float64(child.Width)/box.W, float64(child.Height)/box.H
	for _, unit := range []float64{8, 20, emuPerPoint} {
		if min(x, y) >= unit/1.5 && max(x, y) <= unit*1.5 {
			return unit
		}
	}
	return p.units
}

func (t pptTransform) degrees() float64 { return float64(t.Rotate) / 60000 }

func (p pptPlacement) group(t pptTransform) (pptPlacement, error) {
	box := p.box(t)
	if box.W < 0 || box.H < 0 || t.ChildExtent.Width < 0 || t.ChildExtent.Height < 0 {
		return pptPlacement{}, ErrInvalidOfficeDocument
	}
	sx, sy := 1.0, 1.0
	units := p.childUnits(box, t.ChildExtent)
	cw, ch := float64(t.ChildExtent.Width)/units, float64(t.ChildExtent.Height)/units
	if cw != 0 {
		sx = box.W / cw
	}
	if ch != 0 {
		sy = box.H / ch
	}
	matrix := slidegeom.Around(box.X+box.W/2, box.Y+box.H/2, cw, ch, sx, sy, t.degrees(), t.FlipH, t.FlipV)
	return pptPlacement{
		units:  units,
		points: p.points.Then(matrix.Then(slidegeom.Translate(-float64(t.ChildOffset.X)/units, -float64(t.ChildOffset.Y)/units))),
		sx:     p.sx * sx, sy: p.sy * sy, degrees: p.degrees + t.degrees(),
		flipH: p.flipH != t.FlipH, flipV: p.flipV != t.FlipV,
	}, nil
}

func (l *layout) pptShapes(decoder *xml.Decoder, page *pptPage, targets map[string]packageTarget, fallbackY *float64, depth int, placement pptPlacement, template bool) error {
	files, theme := page.files, page.theme
	if depth > slidegeom.MaxGroupDepth {
		return ErrOfficeTooLarge
	}
	for {
		if err := l.ctx.Err(); err != nil {
			return err
		}
		tok, err := decoder.Token()
		if errors.Is(err, io.EOF) && depth == 0 {
			return nil
		}
		if err != nil {
			return err
		}
		if _, ok := tok.(xml.EndElement); ok {
			return nil // end of the current group
		}
		element, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		page.count++
		if page.count > maxPPTShapes {
			return ErrOfficeTooLarge
		}
		switch element.Name.Local {
		case "grpSp":
			if err := l.pptShapes(decoder, page, targets, fallbackY, depth+1, placement, template); err != nil {
				return err
			}
		case "grpSpPr":
			var group struct {
				Transform *pptTransform `xml:"xfrm"`
			}
			if err := decoder.DecodeElement(&group, &element); err != nil {
				return err
			}
			if group.Transform != nil && depth > 0 {
				placement, err = placement.group(*group.Transform)
				if err != nil {
					return err
				}
			}
		case "sp", "pic", "cxnSp":
			var shape pptShape
			if err := decoder.DecodeElement(&shape, &element); err != nil {
				return err
			}
			if element.Name.Local == "cxnSp" && shape.Geometry.Form == "" {
				shape.Geometry.Form = "line"
			}
			findPicture := pptPictureFiles(files, targets)
			shape.ListStyle.bindPictures(findPicture)
			for i := range shape.Lines {
				shape.Lines[i].Style.bindPicture(findPicture)
			}
			if shape.NonVisual.Hidden || template && (shape.Placeholder != nil || shape.PicturePlaceholder != nil) {
				continue
			}
			styled := page.design.apply(&shape)
			shape.resolveText(page.number)
			styled = styled || pptTextUsesTheme(shape.Lines) || shape.FontRef != nil
			if err := l.pptElement(shape, targets, files, fallbackY, placement, depth > 0, styled, theme); err != nil {
				return err
			}
		case "graphicFrame":
			var frame pptGraphicFrame
			if err := decoder.DecodeElement(&frame, &element); err != nil {
				return err
			}
			if frame.Table != nil {
				frame.Table.bindBulletPictures(pptPictureFiles(files, targets))
				frame.Table.inheritTextSize(&page.design.other)
				style, err := page.styles.forTable(frame.Table.Properties)
				if err != nil {
					return err
				}
				if err := l.pptTable(frame, placement, style, theme); err != nil {
					return err
				}
			} else if frame.Chart != nil {
				if err := l.pptChart(frame, placement, targets, files, &page.chartBudget, theme); err != nil {
					return err
				}
			} else if frame.Diagram != nil {
				if err := l.pptDiagram(page, frame, targets, placement); err != nil {
					return err
				}
			} else if preview := cmp.Or(frame.Preview, frame.Fallback); preview != nil && preview.Image.Blip.ID != "" {
				preview.Transform = &frame.Transform
				if err := l.pptElement(*preview, targets, files, fallbackY, placement, false, false, theme); err != nil {
					return err
				}
			} else if depth > 0 {
				return fmt.Errorf("unsupported PowerPoint group member %s", element.Name.Local)
			}
		case "nvGrpSpPr", "extLst":
			if err := decoder.Skip(); err != nil {
				return err
			}
		default:
			if depth > 0 {
				return fmt.Errorf("unsupported PowerPoint group member %s", element.Name.Local)
			}
			if err := decoder.Skip(); err != nil {
				return err
			}
		}
	}
}

func (l *layout) pptChart(frame pptGraphicFrame, placement pptPlacement, targets map[string]packageTarget, files map[string]*zip.File, budget *int, theme pptTableThemeContext) error {
	part := targets[relatedID(frame.Chart.Attrs)].path
	file, err := findArchivePart(files, part)
	if err != nil {
		return err
	}
	if file == nil {
		return fmt.Errorf("%w: PowerPoint chart relationship is missing", ErrInvalidOfficeDocument)
	}
	data, err := readFile(l.ctx, file, maxText)
	if err != nil {
		return err
	}
	chart, err := decodeDrawingChart(l.ctx, nil, "", data, budget, theme)
	if err != nil {
		return fmt.Errorf("%s: %w", part, err)
	}
	box := placement.box(frame.Transform)
	return l.drawSlideShape(placement.shapeMatrix(box, frame.Transform), box.W, box.H, 1, func(layer *layout, x, y float64) error {
		return layer.sheetChart(chart, chartRect{x: x, y: y, w: box.W, h: box.H}, 1, chartLabelBounds{x, x + box.W})
	})
}

func rgbColor(raw string) (uint8, uint8, uint8, bool) {
	value, err := strconv.ParseUint(raw, 16, 24)
	return uint8(value >> 16), uint8(value >> 8), uint8(value), len(raw) == 6 && err == nil
}

func (l *layout) pptElement(shape pptShape, targets map[string]packageTarget, files map[string]*zip.File, fallbackY *float64, placement pptPlacement, grouped, styled bool, theme pptTableThemeContext) error {
	var coords pptTransform
	if shape.Transform != nil {
		coords = *shape.Transform
	}
	box := placement.box(coords)
	if box.W < 0 || box.H < 0 {
		return ErrInvalidOfficeDocument
	}
	var frame *pptTextFrame
	var appearance pptTextAppearance
	if shape.FontRef != nil {
		appearance.Color = theme.rgb(*shape.FontRef, pptTableRGB{})
	}
	if shape.Body.AutoFit != nil && box.W > 0 && len(shape.Lines) != 0 {
		var err error
		frame, err = l.measurePPTTextFrame(shape.Body, shape.Lines, box.W, theme, appearance)
		if err != nil {
			return err
		}
		if frame.width > 0 {
			box.W = max(box.W, frame.width+frame.left+frame.right)
			box.H = max(box.H, frame.height+frame.top+frame.bottom)
		}
	}
	if box.W == 0 || box.H == 0 {
		switch {
		case shape.connector():
			// Give horizontal and vertical lines a nonempty PDF form.
			box.W, box.H = max(.05, box.W), max(.05, box.H)
		case grouped:
			return fmt.Errorf("PowerPoint group member has no shape bounds")
		default:
			box = slidegeom.Rect{X: .08 * l.width, Y: *fallbackY, W: .84 * l.width, H: max(25, .16*l.height)}
			*fallbackY += box.H
		}
	}
	if frame == nil && styled {
		var err error
		frame, err = l.measurePPTTextFrame(shape.Body, shape.Lines, box.W, theme, appearance)
		if err != nil {
			return err
		}
	}
	matrix := placement.shapeMatrix(box, coords)
	// Theme masters may keep whole palettes outside the printable slide.
	// Do not put their hidden labels into the PDF text layer.
	bounds := matrix.Bounds(box.W, box.H)
	stroke := shape.lineStyle(theme).Width
	if shape.connector() {
		stroke = decoratedLineExtent(&legacyppt.LineStyle{Start: shape.Stroke.Head.arrow(), End: shape.Stroke.Tail.arrow()}, stroke)
	}
	pad := stroke / 2
	if bounds.X-pad > l.width || bounds.Y-pad > l.height || bounds.X+bounds.W+pad < 0 || bounds.Y+bounds.H+pad < 0 {
		return nil
	}
	return l.drawSlideShape(matrix, box.W, box.H, stroke, func(layer *layout, x, y float64) error {
		return layer.pptArtwork(shape, targets, files, x, y, box.W, box.H, grouped, frame, theme)
	})
}

func (p pptPlacement) shapeMatrix(box slidegeom.Rect, coords pptTransform) slidegeom.Matrix {
	// DrawingML applies ancestor transforms to the center and combines their
	// scale, rotation and flips for the artwork.
	x, y := p.points.Apply(box.X+box.W/2, box.Y+box.H/2)
	return slidegeom.Around(x, y, box.W, box.H, p.sx, p.sy, p.degrees+coords.degrees(),
		p.flipH != coords.FlipH, p.flipV != coords.FlipV)
}

func (l *layout) pptArtwork(shape pptShape, targets map[string]packageTarget, files map[string]*zip.File, x, y, w, h float64, grouped bool, frame *pptTextFrame, theme pptTableThemeContext) error {
	if shape.Image.Blip.ID != "" {
		return l.drawPPTPicture(shape.Image, targets, files, x, y, w, h, grouped)
	}
	if shape.PictureFill != nil || shape.Gradient != nil {
		if err := l.pptShapeFill(shape, targets, files, x, y, w, h, theme); err != nil {
			return err
		}
		shape.Fill, shape.FillRef = nil, nil
	}
	if err := l.pptGeometry(shape, x, y, w, h, grouped, theme); err != nil {
		return err
	}
	if frame != nil {
		return l.drawPPTTextFrame(frame, x, y, w, h, shape.Body.Anchor)
	}
	top := y + 2
	for _, paragraph := range shape.Lines {
		if w <= 8 {
			continue
		}
		body, size := paragraph.text()
		lineHeight := size * 1.25
		if hasGothicText(body) || strings.ContainsAny(body, "₀₁₂₃₄₅₆₇₈₉") {
			var err error
			top, err = l.pptParagraphWithFallback(body, x+4, top, w-8, y+h, size, lineHeight)
			if err != nil {
				return err
			}
			continue
		}
		lines, err := l.lines(body, size, w-8)
		if err != nil {
			return err
		}
		for _, line := range lines {
			if top+lineHeight > y+h {
				break
			}
			if err := l.line(line, x+4, top, lineHeight); err != nil {
				return err
			}
			top += lineHeight
		}
	}
	return nil
}

func (s pptShape) strokeWidth() float64 {
	return max(.1, min(100, float64(s.Stroke.Width)/emuPerPoint))
}
