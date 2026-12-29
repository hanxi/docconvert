// Package odf reads the parts shared by OpenDocument text, spreadsheets and presentations.
package odf

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
)

var (
	ErrInvalid  = errors.New("invalid OpenDocument")
	ErrLimit    = errors.New("OpenDocument exceeds conversion limits")
	ErrExternal = errors.New("external OpenDocument resource")
)

// Canonicalize by namespace URI, never by the prefix chosen by the producer.
const ns = "urn:oasis:names:tc:opendocument:xmlns:"

var prefixes = map[string]string{
	"http://openoffice.org/2010/draw": "drawooo",
	ns + "office:1.0":                 "office", ns + "text:1.0": "text", ns + "style:1.0": "style",
	ns + "drawing:1.0": "draw", ns + "table:1.0": "table", ns + "presentation:1.0": "presentation",
	ns + "xsl-fo-compatible:1.0": "fo", ns + "svg-compatible:1.0": "svg", ns + "datastyle:1.0": "number",
	ns + "manifest:1.0": "manifest", ns + "chart:1.0": "chart", ns + "form:1.0": "form",
	ns + "meta:1.0": "meta", ns + "animation:1.0": "anim", ns + "smil-compatible:1.0": "smil",
	"http://www.w3.org/1999/xlink": "xlink", "http://www.w3.org/1998/Math/MathML": "math",
	"http://www.w3.org/XML/1998/namespace": "xml", "http://purl.org/dc/elements/1.1/": "dc",
	"urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0": "loext",
	"urn:org:documentfoundation:names:experimental:calc:xmlns:calcext:1.0": "calcext",
}

func qualified(n xml.Name) string {
	if p := prefixes[n.Space]; p != "" {
		return p + ":" + n.Local
	}
	return "?:" + n.Local
}

type Node struct {
	Name, Value string
	Attr        map[string]string
	Children    []*Node
}

func (n *Node) Get(key string) string {
	if n == nil {
		return ""
	}
	return n.Attr[key]
}
func (n *Node) Child(name string) *Node {
	if n != nil {
		for _, c := range n.Children {
			if c.Name == name {
				return c
			}
		}
	}
	return nil
}
func (n *Node) All(name string) []*Node {
	var nodes []*Node
	var visit func(*Node)
	visit = func(p *Node) {
		for _, c := range p.Children {
			if c.Name == name {
				nodes = append(nodes, c)
			}
			visit(c)
		}
	}
	if n != nil {
		visit(n)
	}
	return nodes
}
func (n *Node) Text() string {
	var b strings.Builder
	if n != nil {
		n.appendText(&b)
	}
	return b.String()
}
func (n *Node) appendText(b *strings.Builder) {
	switch n.Name {
	case "":
		b.WriteString(n.Value)
	case "text:s":
		count, _ := strconv.Atoi(n.Get("text:c"))
		b.WriteString(strings.Repeat(" ", max(count, 1)))
	case "text:tab":
		b.WriteByte('\t')
	case "text:line-break":
		b.WriteByte('\n')
	case "office:binary-data", "office:annotation", "text:tracked-changes":
	default:
		para := false
		for _, c := range n.Children {
			if c.Name == "text:p" || c.Name == "text:h" {
				if para {
					b.WriteByte('\n')
				}
				para = true
			}
			c.appendText(b)
		}
	}
}

// Budget covers all XML parts together, including embedded documents.
type budget struct{ nodes, attrs, text int }

func (b *budget) parse(ctx context.Context, data []byte) (*Node, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var stack []*Node
	var root *Node
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, ErrInvalid
		}
		var n *Node
		switch t := tok.(type) {
		case xml.StartElement:
			b.attrs += len(t.Attr)
			if len(stack) >= 128 || b.attrs > 1000000 || len(t.Attr) > 512 {
				return nil, ErrLimit
			}
			n = &Node{Name: qualified(t.Name)}
			if len(t.Attr) > 0 {
				n.Attr = make(map[string]string, len(t.Attr))
			}
			for _, a := range t.Attr {
				key := qualified(a.Name)
				// MathML uses unqualified attributes even when its elements
				// use an explicit namespace prefix.
				if a.Name.Space == "" && strings.HasPrefix(n.Name, "math:") {
					key = a.Name.Local
				}
				if key[0] == '?' {
					continue
				}
				if _, exists := n.Attr[key]; exists {
					return nil, ErrInvalid
				}
				n.Attr[key] = a.Value
			}
			if n.Name == "text:s" && n.Get("text:c") != "" {
				count, err := strconv.Atoi(n.Get("text:c"))
				if err != nil || count < 1 || count > 65536 {
					return nil, ErrLimit
				}
				b.text += count
			}
		case xml.CharData:
			if len(stack) == 0 {
				if len(bytes.TrimSpace(t)) != 0 {
					return nil, ErrInvalid
				}
				continue
			}
			if stack[len(stack)-1].Name != "office:binary-data" {
				b.text += len(t)
			}
			n = &Node{Value: string(t)}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
			continue
		case xml.Directive:
			return nil, ErrInvalid
		default:
			continue
		}
		b.nodes++
		if b.nodes > 500000 || b.text > 8<<20 {
			return nil, ErrLimit
		}
		if len(stack) == 0 {
			if root != nil {
				return nil, ErrInvalid
			}
			root = n
		} else {
			parent := stack[len(stack)-1]
			parent.Children = append(parent.Children, n)
		}
		if n.Name != "" {
			stack = append(stack, n)
		}
	}
	if root == nil || len(stack) != 0 {
		return nil, ErrInvalid
	}
	return root, nil
}

// Points converts absolute ODF lengths to PDF points. Relative sizes need a
// context (parent font size, column width etc.) and are handled by layout.
func Points(value string, fallback float64) float64 {
	s := strings.TrimSpace(value)
	scale := 1.
	if len(s) >= 2 {
		switch s[len(s)-2:] {
		case "cm":
			scale = 72 / 2.54
		case "mm":
			scale = 72 / 25.4
		case "in":
			scale = 72
		case "pt":
		case "pc":
			scale = 12
		case "px":
			scale = .75
		default:
			return fallback
		}
		s = s[:len(s)-2]
	}
	v, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsNaN(v) || math.Abs(v*scale) > 1e6 {
		return fallback
	}
	return v * scale
}
