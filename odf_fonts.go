package docconvert

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/hanxi/docconvert/internal/legacydoc"
	"github.com/hanxi/docconvert/internal/odf"
)

func odfFontNames(ctx context.Context, src io.ReaderAt, size int64, format string, password []byte) ([]string, error) {
	files, err := checkedArchive(src, size)
	if err != nil {
		return nil, err
	}
	d, err := openODF(ctx, files, format, password)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, root := range []*odf.Node{d.Styles, d.Content} {
		for _, f := range root.All("style:font-face") {
			family := odfFamily(f.Get("svg:font-family"))
			if family == "" {
				family = odfFamily(f.Get("style:name"))
			}
			if family != "" && !slices.Contains(names, family) {
				names = append(names, family)
				if len(names) >= 256 {
					return names, nil
				}
			}
		}
	}
	return names, nil
}

func odfFamily(value string) string {
	first, _, _ := strings.Cut(value, ",")
	return strings.ToLower(strings.Trim(first, " \t'\""))
}

type fontRequest struct{ family, style string }
type documentFaces struct {
	aliases   map[string]string
	embedded  map[fontRequest][]byte
	tried     map[fontRequest]legacydoc.FontFace
	resolve   OfficeFontResolver
	remaining int
}

// Embedded data and document aliases are scoped to the layout. Register only
// faces actually requested by printable text, not the whole style catalog.
func (l *layout) loadODFFonts(d *odf.Document, resolve OfficeFontResolver) error {
	f := &documentFaces{
		aliases: make(map[string]string), embedded: make(map[fontRequest][]byte),
		tried: make(map[fontRequest]legacydoc.FontFace), resolve: resolve, remaining: MaxOfficeFontBytes,
	}
	l.documentFaces = f
	budget := MaxOfficeFontBytes
	for _, root := range []*odf.Node{d.Styles, d.Content} {
		for _, face := range root.All("style:font-face") {
			family := odfFamily(face.Get("svg:font-family"))
			alias := odfFamily(face.Get("style:name"))
			if family == "" {
				family = alias
			}
			if alias != "" {
				f.aliases[alias] = family
			}
			for _, uri := range face.All("svg:font-face-uri") {
				data, err := d.Image(uri)
				if err != nil {
					l.warnings[OfficeLayoutChanged] = true
					continue
				}
				budget -= len(data)
				if budget < 0 {
					return ErrOfficeTooLarge
				}
				_, style, err := OfficeFontMetadata(data)
				if err != nil {
					l.warnings[OfficeLayoutChanged] = true
					continue
				}
				f.embedded[fontRequest{family, style}] = data
			}
		}
	}
	return nil
}

func (l *layout) textFace(family string, bold, italic bool) legacydoc.FontFace {
	if l == nil || l.documentFaces == nil || family == "" {
		return officeTextFace(family, bold, italic)
	}
	f := l.documentFaces
	name := odfFamily(family)
	if real := f.aliases[name]; real != "" {
		name = real
	}
	var variant legacydoc.FontFace
	if bold {
		variant |= 1
	}
	if italic {
		variant |= 2
	}
	req := fontRequest{name, [...]string{"Regular", "Bold", "Italic", "BoldItalic"}[variant]}
	if face, ok := f.tried[req]; ok {
		return face
	}
	face := officeTextFace(name, bold, italic)
	if len(f.tried) >= 256 {
		return face
	}
	data := f.embedded[req]
	if data == nil && f.resolve != nil && f.remaining > 0 {
		data = f.resolve(name, req.style)
	}
	if len(data) == 0 {
		data = f.embedded[fontRequest{name, "Regular"}]
	}
	if len(data) > 0 && len(data) <= f.remaining && len(l.substituteFonts) < 48 {
		f.remaining -= len(data)
		if l.substituteFonts == nil {
			l.substituteFonts = make(map[legacydoc.FontFace]officeFont)
		}
		face = legacydoc.DocumentFont + legacydoc.FontFace(4*len(l.substituteFonts)) + variant
		l.substituteFonts[face] = newOfficeFont(fmt.Sprintf("DocumentFont%d", face), data)
	}
	f.tried[req] = face
	return face
}
