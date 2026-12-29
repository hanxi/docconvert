package odf

import (
	"context"
	"encoding/base64"
	"errors"
	"io/fs"
	"net/url"
	"path"
	"strings"
)

type ReadPart func(name string, limit int64) ([]byte, error)

type Document struct {
	Body, Content, Styles       *Node
	Filename                    string
	IncludeHidden, IncludeNotes bool
	ctx                         context.Context
	budget                      budget
	read                        ReadPart
	styles                      map[styleKey]*Node
	resolved                    map[styleKey]map[string]string
	masters                     map[string]*Node
	firstMaster                 *Node
	images                      map[string][]byte
	objects                     map[string]*Node
}

type kind struct{ body, mime string }

var kinds = map[string]kind{
	"odt": {"office:text", "application/vnd.oasis.opendocument.text"},
	"ods": {"office:spreadsheet", "application/vnd.oasis.opendocument.spreadsheet"},
	"odp": {"office:presentation", "application/vnd.oasis.opendocument.presentation"},
}

func Supports(format string) bool { _, ok := kinds[format]; return ok }

func Open(ctx context.Context, format string, read ReadPart, password []byte) (*Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d := &Document{
		ctx: ctx, read: read,
		styles: make(map[styleKey]*Node), masters: make(map[string]*Node),
		images: make(map[string][]byte), objects: make(map[string]*Node),
	}
	k, ok := kinds[format]
	if !ok {
		return nil, ErrInvalid
	}
	data, err := read("mimetype", 256)
	if err == nil {
		if strings.TrimSpace(string(data)) != k.mime {
			return nil, ErrInvalid
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	manifest, err := d.xml("META-INF/manifest.xml", 2<<20)
	if err == nil {
		if manifest.Name != "manifest:manifest" {
			return nil, ErrInvalid
		}
		if err = d.openManifest(manifest, k.mime, password); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	d.Content, err = d.xml("content.xml", 32<<20)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	if d.Content.Name != "office:document-content" {
		return nil, ErrInvalid
	}
	d.Body = d.Content.Child("office:body").Child(k.body)
	if d.Body == nil {
		return nil, ErrInvalid
	}
	d.Styles, err = d.xml("styles.xml", 16<<20)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if d.Styles != nil && d.Styles.Name != "office:document-styles" {
		return nil, ErrInvalid
	}
	d.indexStyles(d.Styles)
	d.indexStyles(d.Content)
	return d, nil
}

func (d *Document) xml(name string, limit int64) (*Node, error) {
	data, err := d.read(name, limit)
	if err != nil {
		return nil, err
	}
	return d.budget.parse(d.ctx, data)
}

func resource(n *Node) (string, error) {
	u, err := url.Parse(n.Get("xlink:href"))
	if err != nil || u.IsAbs() || u.Host != "" || u.RawQuery != "" || strings.Contains(u.Path, "\\") {
		return "", ErrExternal
	}
	name := path.Clean(u.Path)
	if !fs.ValidPath(name) || name == "." {
		return "", ErrInvalid
	}
	return name, nil
}

func (d *Document) Image(n *Node) ([]byte, error) {
	const limit = 16 << 20
	if data := n.Child("office:binary-data"); data != nil {
		var encoded strings.Builder
		for _, part := range data.Children {
			for c := range strings.FieldsSeq(part.Value) {
				encoded.WriteString(c)
			}
		}
		if base64.StdEncoding.DecodedLen(encoded.Len()) > limit {
			return nil, ErrLimit
		}
		return base64.StdEncoding.DecodeString(encoded.String())
	}
	name, err := resource(n)
	if err != nil {
		return nil, err
	}
	if data, ok := d.images[name]; ok {
		return data, nil
	}
	data, err := d.read(name, limit)
	if err == nil {
		d.images[name] = data
	}
	return data, err
}

func (d *Document) Object(n *Node) (*Node, error) {
	if n == nil {
		return nil, ErrInvalid
	}
	// Linked objects may contain extension placeholders such as loext:p.
	if n.Get("xlink:href") == "" {
		for _, child := range n.Children {
			switch child.Name {
			case "office:document", "office:document-content", "chart:chart", "math:math":
				return child, nil
			}
		}
		return nil, ErrInvalid
	}
	name, err := resource(n)
	if err != nil {
		return nil, err
	}
	if obj := d.objects[name]; obj != nil {
		return obj, nil
	}
	obj, err := d.xml(name+"/content.xml", 8<<20)
	if err == nil {
		d.objects[name] = obj
	}
	return obj, err
}
