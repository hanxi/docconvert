package docconvert

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
)

// SmartArt stores the algorithm inputs in diagramData. When Office has
// already laid out the diagram, dataModelExt identifies its drawing in the
// parent slide's relationships. The drawing owns a separate set of images.
func (l *layout) pptDiagram(page *pptPage, frame pptGraphicFrame, targets map[string]packageTarget, placement pptPlacement) error {
	data := targets[frame.Diagram.Data]
	switch data.kind {
	case "http://schemas.openxmlformats.org/officeDocument/2006/relationships/diagramData", "http://purl.oclc.org/ooxml/officeDocument/relationships/diagramData":
	default:
		return nil
	}
	var model struct {
		Extension struct {
			ID string `xml:"relId,attr"`
		} `xml:"extLst>ext>dataModelExt"`
	}
	if err := readPPTPart(l.ctx, page.files, data.path, &model); err != nil {
		return err
	}
	drawing := targets[model.Extension.ID]
	if model.Extension.ID == "" || drawing.kind != "http://schemas.microsoft.com/office/2007/relationships/diagramDrawing" {
		return nil // No cached artwork. The slide carries a layout warning.
	}
	var rendered struct {
		Tree struct {
			Body []byte `xml:",innerxml"`
		} `xml:"spTree"`
	}
	if err := readPPTPart(l.ctx, page.files, drawing.path, &rendered); err != nil {
		return err
	}
	rels, err := packageRelationships(l.ctx, page.files, drawing.path)
	if err != nil {
		return err
	}
	// Drawing coordinates are relative to the frame's top left, with
	// the same extents and no additional scale.
	frame.Transform.ChildExtent = frame.Transform.Extent
	placement, err = placement.group(frame.Transform)
	if err != nil {
		return err
	}
	decoder := xml.NewDecoder(bytes.NewReader(rendered.Tree.Body))
	var fallbackY float64
	for {
		if err := l.ctx.Err(); err != nil {
			return err
		}
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if start.Name.Local != "sp" {
			if err := decoder.Skip(); err != nil {
				return err
			}
			continue
		}
		page.count++
		if page.count > maxPPTShapes {
			return ErrOfficeTooLarge
		}
		var shape pptShape
		if err := decoder.DecodeElement(&shape, &start); err != nil {
			return err
		}
		if shape.NonVisual.Hidden || shape.Transform == nil {
			continue
		}
		page.design.apply(&shape)
		shape.resolveText(page.number)
		// A diagram label can have its own position, width and rotation.
		// Keep it independent of the ellipse or other geometry underneath.
		text := shape.Lines
		if shape.TextTransform != nil {
			shape.Lines = nil
		}
		if err := l.pptElement(shape, rels, page.files, &fallbackY, placement, false, true, page.theme); err != nil {
			return err
		}
		if shape.TextTransform != nil && len(text) > 0 {
			label := pptShape{Transform: shape.TextTransform, Body: shape.Body, Lines: text}
			// The cached diagram supplies its own line breaks. A substitute
			// font must not split a short word into another line.
			label.Body.Wrap = "none"
			if err := l.pptElement(label, rels, page.files, &fallbackY, placement, false, true, page.theme); err != nil {
				return err
			}
		}
	}
}
