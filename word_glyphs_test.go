package docconvert

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"golang.org/x/image/font/gofont/goregular"
)

func TestDOCXDynamicGlyphCoverage(t *testing.T) {
	extra, err := os.ReadFile("testdata/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, missing string
		available     bool
	}{
		{"absent", "玕", false}, {"installed", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := minimalDOCXWithText(t, "A玕玕B")
			var out bytes.Buffer
			var missing string
			converter := NewOfficeConverter(goregular.TTF, "").WithOfficeFonts(func(name, style string) []byte {
				if tc.available && name == "extra" && style == "Regular" {
					return extra
				}
				return nil
			}).WithDOCXGlyphFallback(func() []string { return []string{"extra"} }, func(chars string) { missing = chars })
			warnings, err := converter.Convert(t.Context(), bytes.NewReader(src), int64(len(src)), &out, "docx")
			if err != nil {
				t.Fatal(err)
			}
			if missing != tc.missing || slices.Contains(warnings, OfficeMissingGlyphs) != (tc.missing != "") {
				t.Fatalf("missing %q, warnings %v", missing, warnings)
			}
			if !tc.available {
				return
			}
			d, err := pdf.Open(t.Context(), bytes.NewReader(out.Bytes()), int64(out.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			page, err := d.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			text, err := page.Text(t.Context())
			if err != nil || !strings.Contains(strings.Join(strings.Fields(text.Text), ""), "A玕玕B") {
				t.Fatalf("text=%q err=%v", text.Text, err)
			}
		})
	}
}

func TestDOCXDeclaredFontCoversMissingGlyph(t *testing.T) {
	data, err := os.ReadFile("testdata/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	src := minimalDOCXWithText(t, `A</w:t></w:r><w:r><w:rPr><w:rFonts w:eastAsia="Test Family"/></w:rPr><w:t>玕`+"\u200c")
	converter := NewOfficeConverter(goregular.TTF, "").WithOfficeFonts(func(name, style string) []byte {
		if name == "test family" && style == "Regular" {
			return data
		}
		return nil
	})
	var out bytes.Buffer
	warnings, err := converter.Convert(t.Context(), bytes.NewReader(src), int64(len(src)), &out, "docx")
	if err != nil || slices.Contains(warnings, OfficeMissingGlyphs) {
		t.Fatalf("declared font and join control: %v %v", warnings, err)
	}
}
