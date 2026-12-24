package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/hanxi/docconvert/photopdf"
	"golang.org/x/image/font/sfnt"
)

const maxFontBytes = 24 << 20

// chineseSample are common characters a Chinese fallback font must cover.
const chineseSample = "中文的一是不了人国"

var errNoFont = errors.New("no system font with Chinese glyphs was found; " +
	"pass -font PATH with a TrueType font (.ttf or .ttc), " +
	"for example -font /usr/share/fonts/truetype/wqy/wqy-zenhei.ttc")

// resolveFont returns the fallback font and where it came from. An explicit
// path is used as given. Otherwise a system font is searched for.
func resolveFont(path string) (font []byte, source string, err error) {
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", fmt.Errorf("read font: %w", err)
		}
		if len(data) == 0 || len(data) > maxFontBytes {
			return nil, "", fmt.Errorf("font %s must be between 1 byte and 24 MiB", path)
		}
		font, err := fontFromFile(data, false)
		if err != nil {
			return nil, "", fmt.Errorf("font %s: %w", path, err)
		}
		return font, path, nil
	}
	return systemFont()
}

// fontFromFile returns a standalone TrueType face from a font file. A
// collection is reduced to one face, preferring Simplified Chinese names.
// With requireCJK the face must also cover common Chinese characters.
func fontFromFile(data []byte, requireCJK bool) ([]byte, error) {
	count, ok := collectionFaceCount(data)
	if !ok {
		if err := checkFont(data, requireCJK); err != nil {
			return nil, err
		}
		return data, nil
	}
	preferred, rest := make([]int, 0, count), make([]int, 0, count)
	for i := 0; i < count; i++ {
		family, hasGlyf, err := collectionFace(data, i)
		if err != nil {
			return nil, err
		}
		if !hasGlyf {
			continue
		}
		if isSimplifiedChinese(family) {
			preferred = append(preferred, i)
		} else {
			rest = append(rest, i)
		}
	}
	var lastErr error
	for _, index := range append(preferred, rest...) {
		face, err := extractCollectionFace(data, index)
		if err != nil {
			lastErr = err
			continue
		}
		if err := checkFont(face, requireCJK); err != nil {
			lastErr = err
			continue
		}
		return face, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("the font collection has no TrueType face; OpenType/CFF fonts such as Noto Sans CJK .otc are not supported")
}

func isSimplifiedChinese(family string) bool {
	return strings.Contains(family, "SC") || strings.Contains(family, "Simplified") ||
		strings.Contains(family, "简") || strings.Contains(family, "CN")
}

// checkFont verifies that data is a TrueType font the PDF writers accept.
func checkFont(data []byte, requireCJK bool) error {
	face, err := sfnt.Parse(data)
	if err != nil {
		return fmt.Errorf("not a valid font: %w", err)
	}
	if !hasTable(data, "glyf") {
		return errors.New("the font has no TrueType outlines (glyf); OpenType/CFF fonts such as Noto Sans CJK .otc are not supported")
	}
	if requireCJK && !coversChinese(face) {
		return errors.New("the font has no Chinese glyphs")
	}
	return nil
}

// hasTable reports whether a standalone sfnt program has a table.
func hasTable(data []byte, tag string) bool {
	if len(data) < 12 {
		return false
	}
	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	if 12+16*numTables > len(data) {
		return false
	}
	for i := 0; i < numTables; i++ {
		if string(data[12+16*i:16+16*i]) == tag {
			return true
		}
	}
	return false
}

func coversChinese(face *sfnt.Font) bool {
	var buffer sfnt.Buffer
	for _, r := range chineseSample {
		index, err := face.GlyphIndex(&buffer, r)
		if err != nil || index == 0 {
			return false
		}
	}
	return true
}

// paperSize returns the page dimensions of a named paper in millimeters.
// Unknown names are rejected instead of silently falling back to A4.
func paperSize(name string) (float64, float64, error) {
	if _, ok := paperNames[name]; !ok {
		return 0, 0, fmt.Errorf("unknown paper %q, choose one of: %s", name, paperList)
	}
	_, size := photopdf.StandardPaper(name)
	return size.Wd, size.Ht, nil
}

var paperNames = map[string]bool{
	"A4": true, "A5": true, "A3": true, "A2": true, "A1": true,
	"Letter": true, "Legal": true, "5inch": true, "6inch": true, "7inch": true,
	"8inch": true, "10inch": true,
}

const paperList = "A4, A5, A3, A2, A1, Letter, Legal, 5inch, 6inch, 7inch, 8inch, 10inch"
