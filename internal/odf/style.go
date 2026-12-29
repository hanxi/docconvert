package odf

import (
	"maps"
	"slices"
	"strings"
)

type styleKey struct{ family, name string }

func (d *Document) indexStyles(root *Node) {
	for _, group := range []string{"office:styles", "office:automatic-styles", "office:master-styles", "office:font-face-decls"} {
		parent := root.Child(group)
		if parent == nil {
			continue
		}
		for _, s := range parent.Children {
			name := s.Get("style:name")
			family := s.Get("style:family")
			switch s.Name {
			case "style:master-page":
				if d.firstMaster == nil {
					d.firstMaster = s
				}
				d.masters[name] = s
			case "style:default-style":
				name = ""
			case "style:style":
			case "style:page-layout":
				family = "page-layout"
			case "style:font-face":
				family = "font-face"
			case "text:list-style":
				family = "list"
			default:
				if strings.HasPrefix(s.Name, "number:") {
					family = "number"
				} else {
					continue
				}
			}
			d.styles[styleKey{family, name}] = s
		}
	}
}
func (d *Document) NamedNode(family, name string) *Node { return d.styles[styleKey{family, name}] }

// Named returns a fresh map so layout can overlay direct formatting safely.
func (d *Document) Named(family, name string) map[string]string {
	key := styleKey{family, name}
	if cached := d.resolved[key]; cached != nil {
		return maps.Clone(cached)
	}
	props := map[string]string{}
	overlay := func(n *Node) {
		if n == nil {
			return
		}
		maps.Copy(props, n.Attr)
		for _, c := range n.Children {
			if strings.HasSuffix(c.Name, "-properties") {
				maps.Copy(props, c.Attr)
			}
		}
	}
	overlay(d.NamedNode(family, ""))
	var parents []*Node
	for name != "" && len(parents) < 32 {
		s := d.NamedNode(family, name)
		if s == nil || slices.Contains(parents, s) {
			break
		}
		parents = append(parents, s)
		name = s.Get("style:parent-style-name")
	}
	for i := len(parents) - 1; i >= 0; i-- {
		overlay(parents[i])
	}
	if len(d.resolved) < 2048 && len(props) <= 128 {
		if d.resolved == nil {
			d.resolved = make(map[styleKey]map[string]string)
		}
		d.resolved[key] = maps.Clone(props)
	}
	return props
}

func (d *Document) Style(n *Node) map[string]string {
	if n == nil {
		return map[string]string{}
	}
	switch n.Name {
	case "text:p", "text:h":
		return d.Named("paragraph", n.Get("text:style-name"))
	case "text:span", "text:a", "text:ruby-text":
		return d.Named("text", n.Get("text:style-name"))
	case "text:section":
		return d.Named("section", n.Get("text:style-name"))
	case "table:table", "table:table-column", "table:table-row", "table:table-cell", "table:covered-table-cell":
		family := strings.TrimPrefix(n.Name, "table:")
		if family == "covered-table-cell" {
			family = "table-cell"
		}
		return d.Named(family, n.Get("table:style-name"))
	case "draw:page", "style:master-page", "presentation:notes":
		return d.Named("drawing-page", n.Get("draw:style-name"))
	}
	p := d.Named("graphic", n.Get("draw:style-name"))
	if v := n.Get("presentation:style-name"); v != "" {
		maps.Copy(p, d.Named("presentation", v))
	}
	if v := n.Get("draw:text-style-name"); v != "" {
		maps.Copy(p, d.Named("paragraph", v))
	}
	return p
}
func (d *Document) Page(name string) (*Node, map[string]string) {
	m := d.masters[name]
	if m == nil {
		m = d.firstMaster
	}
	return m, d.Named("page-layout", m.Get("style:page-layout-name"))
}
