package docconvert

import (
	"cmp"
	"strings"

	"github.com/hanxi/docconvert/internal/odf"
)

// Only the printable state of a form is used. No events, data sources,
// scripts or submit actions are copied to the outgoing PDF.
func (s *odpDeck) control(l *layout, n *odf.Node, style map[string]string, x, y, w, h float64) error {
	control := s.controls[n.Get("draw:control")]
	if control == nil {
		l.warnings[OfficeLayoutChanged] = true
		return nil
	}
	if control.Get("form:printable") == "false" || control.Name == "form:hidden" || control.Name == "form:password" || control.Get("form:echo-char") != "" {
		return nil
	}
	st := odpMerge(map[string]string{"fo:font-size": "11pt", "fo:padding": "2pt", "draw:textarea-vertical-align": "middle"}, style)
	label := control.Get("form:label")
	switch control.Name {
	case "form:checkbox", "form:radio":
		size := min(12, w, h)
		checked := cmp.Or(control.Get("form:current-state"), control.Get("form:state")) == "checked" || cmp.Or(control.Get("form:current-selected"), control.Get("form:selected")) == "true"
		top := y + (h-size)/2
		l.pdf.SaveGraphicsState()
		l.pdf.SetStrokeColor(0, 0, 0)
		l.pdf.SetFillColor(0, 0, 0)
		l.pdf.SetLineWidth(.8)
		if control.Name == "form:radio" {
			drawSlideEllipse(&l.pdf, x, top, size, size, "D")
			if checked {
				drawSlideEllipse(&l.pdf, x+size*.2, top+size*.2, size*.6, size*.6, "F")
			}
		} else {
			l.pdf.RectFromUpperLeft(x, top, size, size)
			if checked {
				l.pdf.Line(x+size*.15, top+size*.45, x+size*.4, top+size*.75)
				l.pdf.Line(x+size*.4, top+size*.75, x+size*.9, top+size*.2)
			}
		}
		l.pdf.RestoreGraphicsState()
		x += size + 2
		w -= size + 2
	case "form:button", "form:fixed-text":
		if control.Name == "form:button" {
			st["fo:text-align"] = "center"
		}
	case "form:listbox":
		var labels []string
		for _, item := range control.Children {
			if item.Name != "form:option" || cmp.Or(item.Get("form:current-selected"), item.Get("form:selected")) != "true" {
				continue
			}
			labels = append(labels, cmp.Or(item.Get("form:label"), item.Get("form:value")))
		}
		label = strings.Join(labels, ", ")
	default:
		label = cmp.Or(control.Get("form:current-value"), control.Get("form:value"), label)
	}
	if w <= 0 {
		return nil
	}
	if err := s.paint(l, nil, st, x, y, w, h); err != nil {
		return err
	}
	if control.Child("text:p") != nil {
		return s.textBox(l, control, st, x, y, w, h)
	}
	para := &odf.Node{Name: "text:p", Children: []*odf.Node{{Value: label}}}
	return s.textFrame(l, []odpParagraph{{node: para}}, st, x, y, w, h)
}
