package docconvert

import (
	"context"
	"io"
	"slices"
	"strings"

	"golang.org/x/image/font/sfnt"
)

// WithDOCXGlyphFallback supplies additional family names only when the
// document needs glyphs outside the default faces. The same OfficeFontResolver
// and byte budget apply. report receives up to 32 distinct missing characters.
func (c *OfficeConverter) WithDOCXGlyphFallback(families func() []string, report func(string)) *OfficeConverter {
	c.glyphFamilies = families
	c.reportGlyphs = report
	return c
}

type wordGlyphs struct {
	seen    map[rune]bool
	missing []rune
	fonts   map[rune][]byte
}

func (g *wordGlyphs) need(ch rune) {
	if !g.seen[ch] && len(g.missing) < 4096 {
		g.seen[ch] = true
		g.missing = append(g.missing, ch)
	}
}

// Match once per distinct character. Keep the backing slices for the
// renderer, so a character is printed with the same face that passed preflight.
func (c *OfficeConverter) matchWordGlyphs(ctx context.Context, src io.ReaderAt, size int64, g *wordGlyphs) error {
	if len(g.missing) == 0 || c.namedFonts == nil && c.substituteFonts == nil {
		return nil
	}
	names, err := DOCXFontNames(src, size)
	if err != nil {
		return err
	}
	if c.glyphFamilies != nil {
		names = append(names, c.glyphFamilies()...)
	}
	checked := make(map[*byte]bool)
	seenNames := make(map[string]bool)
	remaining := MaxOfficeFontBytes
	var scratch sfnt.Buffer
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" || seenNames[name] {
			continue
		}
		seenNames[name] = true
		for _, style := range [][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
			data := c.resolveDOCXFont(name, style[0], style[1])
			if len(data) == 0 || len(data) > remaining || checked[&data[0]] {
				continue
			}
			checked[&data[0]] = true
			remaining -= len(data)
			if _, _, err := OfficeFontMetadata(data); err != nil {
				continue
			}
			face, err := sfnt.Parse(data)
			if err != nil {
				continue
			}
			g.missing = slices.DeleteFunc(g.missing, func(ch rune) bool {
				id, err := face.GlyphIndex(&scratch, ch)
				if err != nil || id == 0 {
					return false
				}
				g.fonts[ch] = data
				return true
			})
			if len(g.missing) == 0 {
				return nil
			}
		}
	}
	return nil
}
