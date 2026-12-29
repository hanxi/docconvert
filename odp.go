package docconvert

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hanxi/docconvert/internal/odf"
	"github.com/hanxi/docconvert/internal/slidegeom"
)

// A slide and its notes share fields and the sequence number. Index reusable
// XML definitions once; the artwork of a master is resolved against each slide.
type odpDeck struct {
	*odf.Document
	defs                              map[[2]string]*odf.Node
	hiddenLayers                      map[string]bool
	page                              *odf.Node
	number                            int
	objects, cells, text, imageBudget int
	work, paths, pixels               int
	anchors                           map[string]bool
	controls                          map[string]*odf.Node
}

func newODFDrawings(d *odf.Document) *odpDeck {
	s := odpDeck{
		Document: d, defs: map[[2]string]*odf.Node{},
		hiddenLayers: map[string]bool{}, anchors: map[string]bool{}, controls: map[string]*odf.Node{},
		cells: maxCells, imageBudget: maxExpanded, objects: 50000, text: 8 << 20,
		work: 1_000_000, paths: 4 << 20, pixels: 80_000_000,
	}
	for _, page := range d.Body.Children {
		if page.Name == "draw:page" && s.printable(page) && page.Get("draw:name") != "" {
			s.anchors[page.Get("draw:name")] = true
		}
	}
	for _, group := range d.Body.All("form:form") {
		for _, ctrl := range group.Children {
			id := cmp.Or(ctrl.Get("xml:id"), ctrl.Get("form:id"))
			if id != "" {
				s.controls[id] = ctrl
			}
		}
	}
	for _, root := range []*odf.Node{d.Styles, d.Content} {
		for _, name := range []string{"draw:layer", "draw:gradient", "draw:fill-image", "text:list-style", "presentation:date-time-decl", "presentation:header-decl", "presentation:footer-decl"} {
			for _, n := range root.All(name) {
				key := cmp.Or(n.Get("draw:name"), n.Get("style:name"), n.Get("presentation:name"))
				if name == "draw:layer" {
					display := n.Get("draw:display")
					s.hiddenLayers[key] = display == "none" || display == "screen"
				} else if key != "" {
					s.defs[[2]string{name, key}] = n
				}
			}
		}
	}
	return &s
}

func (s *odpDeck) printable(page *odf.Node) bool {
	return s.IncludeHidden || page.Get("presentation:visibility") != "hidden" && s.Style(page)["presentation:visibility"] != "hidden"
}

func (l *layout) renderODP(d *odf.Document) error {
	s := newODFDrawings(d)
	type sheet struct {
		number int
		page   *odf.Node
	}
	var notes []sheet
	for _, page := range d.Body.Children {
		if page.Name != "draw:page" {
			continue
		}
		s.number++
		if s.number > maxPages {
			return ErrOfficeTooLarge
		}
		if !s.printable(page) {
			continue
		}
		if err := s.printPage(l, page); err != nil {
			return fmt.Errorf("slide %d: %w", s.number, err)
		}
		if d.IncludeNotes && page.Child("presentation:notes") != nil {
			notes = append(notes, sheet{s.number, page})
		}
	}
	if l.pdf.GetNumberOfPages() == 0 {
		return fmt.Errorf("%w: presentation contains no printable slides", ErrInvalidOfficeDocument)
	}
	// Notes follow the presentation in PDF export order.
	for _, note := range notes {
		page := note.page
		s.page = page
		s.number = note.number
		if err := s.printNotes(l, page.Child("presentation:notes")); err != nil {
			return fmt.Errorf("notes %d: %w", s.number, err)
		}
	}
	return nil
}

func odpMerge(styles ...map[string]string) map[string]string {
	result := make(map[string]string)
	for _, m := range styles {
		maps.Copy(result, m)
	}
	return result
}

func (s *odpDeck) printPage(l *layout, page *odf.Node) error {
	s.page = page
	master, props := s.Page(page.Get("draw:master-page-name"))
	l.width = odf.Points(props["fo:page-width"], 28*72/2.54)
	l.height = odf.Points(props["fo:page-height"], 21*72/2.54)
	if l.width < 36 || l.width > 3000 || l.height < 36 || l.height > 3000 {
		return ErrInvalidOfficeDocument
	}
	if err := l.page(); err != nil {
		return err
	}
	if name := page.Get("draw:name"); name != "" {
		l.pdf.SetY(0)
		l.pdf.SetAnchor(name)
	}
	return s.drawPage(l, master, page, slidegeom.Translate(0, 0))
}

func (s *odpDeck) drawPage(l *layout, master, page *odf.Node, m slidegeom.Matrix) error {
	style := s.Style(page)
	if master != nil {
		style = odpMerge(s.Style(master), style)
	}
	if style["presentation:background-visible"] != "false" {
		if err := s.background(l, style, m); err != nil {
			return err
		}
	}
	if master != nil && style["presentation:background-objects-visible"] != "false" {
		if err := s.layer(l, master, m, style, 0); err != nil {
			return err
		}
	}
	return s.layer(l, page, m, nil, 0)
}

func (s *odpDeck) printNotes(l *layout, notes *odf.Node) error {
	master, props := s.Page(s.page.Get("draw:master-page-name"))
	template := master.Child("presentation:notes")
	spec := s.Named("page-layout", template.Get("style:page-layout-name"))
	l.width, l.height = odf.Points(spec["fo:page-width"], pageWidth), odf.Points(spec["fo:page-height"], pageHeight)
	if l.width < 36 || l.height < 36 || max(l.width, l.height) > 3000 {
		return ErrInvalidOfficeDocument
	}
	if err := l.page(); err != nil {
		return err
	}
	st := odpMerge(s.Style(template), s.Style(notes))
	if err := s.background(l, st, slidegeom.Translate(0, 0)); err != nil {
		return err
	}
	if template != nil {
		if err := s.layer(l, template, slidegeom.Translate(0, 0), st, 0); err != nil {
			return err
		}
	}
	if thumb := notes.Child("draw:page-thumbnail"); thumb != nil {
		w, h := odf.Points(props["fo:page-width"], 28*72/2.54), odf.Points(props["fo:page-height"], 21*72/2.54)
		m := slidegeom.Matrix{A: odf.Points(thumb.Get("svg:width"), l.width*.8) / w, D: odf.Points(thumb.Get("svg:height"), l.height*.4) / h, X: odf.Points(thumb.Get("svg:x"), l.width*.1), Y: odf.Points(thumb.Get("svg:y"), l.height*.05)}
		// Render the thumbnail as one form, preserving text sizes and stroke widths.
		if err := l.drawSlideShape(m, w, h, 0, func(layer *layout, x, y float64) error {
			layer.pdf.SaveGraphicsState()
			defer layer.pdf.RestoreGraphicsState()
			layer.clipChart(chartRect{x: x, y: y, w: w, h: h})
			layer.width, layer.height = w, h
			return s.drawPage(layer, master, s.page, slidegeom.Translate(x, y))
		}); err != nil {
			return err
		}
	}
	return s.layer(l, notes, slidegeom.Translate(0, 0), nil, 0)
}

func odpZ(n *odf.Node) int {
	z, _ := strconv.Atoi(n.Get("draw:z-index"))
	return z
}

func (s *odpDeck) layer(l *layout, n *odf.Node, m slidegeom.Matrix, master map[string]string, depth int) error {
	if depth > slidegeom.MaxGroupDepth {
		return ErrOfficeTooLarge
	}
	s.work -= len(n.Children)
	if s.work < 0 {
		return ErrOfficeTooLarge
	}
	items := make([]*odf.Node, 0, len(n.Children))
	for _, obj := range n.Children {
		if display := obj.Get("draw:display"); display == "none" || display == "screen" {
			continue
		}
		if !strings.HasPrefix(obj.Name, "draw:") || obj.Name == "draw:page-thumbnail" || obj.Get("presentation:placeholder") == "true" || s.hiddenLayers[obj.Get("draw:layer")] {
			continue
		}
		// Master placeholders hold design-time sample text. Footer and number
		// fields are the exception, and are controlled by the current page.
		if class := obj.Get("presentation:class"); master != nil && class != "" {
			switch class {
			case "header", "footer", "date-time", "page-number":
				if master["presentation:display-"+class] == "false" {
					continue
				}
			default:
				continue
			}
		}
		items = append(items, obj)
	}
	slices.SortStableFunc(items, func(a, b *odf.Node) int { return cmp.Compare(odpZ(a), odpZ(b)) })
	for _, obj := range items {
		if err := l.ctx.Err(); err != nil {
			return err
		}
		s.objects--
		if s.objects < 0 {
			return ErrOfficeTooLarge
		}
		transform, err := odpTransform(obj.Get("draw:transform"))
		if err != nil {
			return err
		}
		cm := m.Then(transform)
		switch obj.Name {
		case "draw:g", "draw:a":
			err = s.layer(l, obj, cm, master, depth+1)
		case "draw:line", "draw:connector", "draw:measure":
			err = s.line(l, obj, cm)
		case "draw:frame", "draw:custom-shape", "draw:rect", "draw:ellipse", "draw:circle", "draw:polygon", "draw:polyline", "draw:path", "draw:caption", "draw:regular-polygon", "draw:control":
			err = s.shape(l, obj, cm)
		default:
			l.warnings[OfficeLayoutChanged] = true
		}
		if err != nil {
			return fmt.Errorf("%s: %w", obj.Name, err)
		}
	}
	return nil
}

func (s *odpDeck) shape(l *layout, n *odf.Node, m slidegeom.Matrix) error {
	style := s.Style(n)
	if style["style:print-content"] == "false" {
		return nil
	}
	w, h := odf.Points(n.Get("svg:width"), odf.Points(style["fo:min-width"], 0)), odf.Points(n.Get("svg:height"), odf.Points(style["fo:min-height"], 0))
	if w <= 0 || h <= 0 {
		if n.Name != "draw:path" && n.Name != "draw:polyline" {
			l.warnings[OfficeLayoutChanged] = true
			return nil
		}
		w, h = max(w, .05), max(h, .05)
	}
	m = m.Then(slidegeom.Translate(odf.Points(n.Get("svg:x"), 0), odf.Points(n.Get("svg:y"), 0)))
	g := n.Child("draw:enhanced-geometry")
	flipX := g.Get("draw:mirror-horizontal") == "true" || strings.Contains(style["style:mirror"], "horizontal")
	flipY := g.Get("draw:mirror-vertical") == "true" || strings.Contains(style["style:mirror"], "vertical")
	if flipX || flipY {
		m = m.Then(slidegeom.Shape(slidegeom.Rect{W: w, H: h}, 0, flipX, flipY))
	}
	bounds := m.Bounds(w, h)
	if !(math.Abs(bounds.X) <= 1e6 && math.Abs(bounds.Y) <= 1e6 && bounds.W <= 1e6 && bounds.H <= 1e6) {
		return ErrOfficeTooLarge
	}
	if bounds.X > l.width || bounds.Y > l.height || bounds.X+bounds.W < 0 || bounds.Y+bounds.H < 0 {
		return nil
	}
	return l.drawSlideShape(m, w, h, min(100, odf.Points(style["svg:stroke-width"], 1)), func(layer *layout, x, y float64) error {
		return s.artwork(layer, n, style, x, y, w, h)
	})
}

func (s *odpDeck) artwork(l *layout, n *odf.Node, style map[string]string, x, y, w, h float64) error {
	if n.Name == "draw:control" {
		return s.control(l, n, style, x, y, w, h)
	}
	if n.Name == "draw:line" {
		local := &odf.Node{Name: n.Name, Attr: maps.Clone(n.Attr), Children: n.Children}
		if local.Attr == nil {
			local.Attr = make(map[string]string)
		}
		local.Attr["svg:x1"], local.Attr["svg:y1"] = "0", "0"
		local.Attr["svg:x2"] = strconv.FormatFloat(w, 'f', 5, 64) + "pt"
		local.Attr["svg:y2"] = strconv.FormatFloat(h, 'f', 5, 64) + "pt"
		return s.line(l, local, slidegeom.Translate(x, y))
	}
	if err := s.geometry(l, n, style, x, y, w, h); err != nil {
		return err
	}
	if table := n.Child("table:table"); table != nil {
		return s.table(l, table, x, y, w, h)
	}
	if box := n.Child("draw:text-box"); box != nil {
		return s.textBox(l, box, style, x, y, w, h)
	}
	if obj := n.Child("draw:object"); obj != nil {
		root, err := s.Object(obj)
		if err != nil && !errors.Is(err, odf.ErrExternal) && !errors.Is(err, odf.ErrInvalid) && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if errors.Is(err, odf.ErrExternal) {
			l.warnings[OfficeExternalImages] = true
		}
		if root != nil {
			if root.Name == "math:math" {
				return l.drawODFMath(root, x, y, w, h)
			}
			if maths := root.All("math:math"); len(maths) > 0 {
				return l.drawODFMath(maths[0], x, y, w, h)
			}
			if chart, e := odfChart(root); e == nil && w >= 75 && h >= 65 {
				for _, series := range chart.Series {
					s.work -= len(series.Values)
				}
				if s.work < 0 {
					return ErrOfficeTooLarge
				}
				return l.sheetChart(chart, chartRect{x: x, y: y, w: w, h: h}, 1, chartLabelBounds{x, x + w})
			} else if errors.Is(e, ErrOfficeTooLarge) || errors.Is(e, odf.ErrLimit) {
				return e
			}
		}
		l.warnings[OfficeLayoutChanged] = true
	}
	// Producers may store a bitmap preview alongside a vector original.
	for _, item := range n.Children {
		if item.Name == "draw:image" {
			if ok, err := s.picture(l, item, style, x, y, w, h); ok || err != nil {
				return err
			}
		}
	}
	if n.Child("draw:image") != nil || n.Child("draw:object-ole") != nil || n.Child("draw:plugin") != nil {
		l.warnings[OfficeLayoutChanged] = true
	}
	return s.textBox(l, n, style, x, y, w, h)
}
