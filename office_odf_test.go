package docconvert

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"golang.org/x/image/font/gofont/goregular"
)

func odfTestFile(t *testing.T, format, body, styles string) []byte {
	t.Helper()
	kind := map[string]string{"odt": "text", "ods": "spreadsheet", "odp": "presentation"}[format]
	if kind == "" {
		t.Fatal("unknown ODF test format")
	}
	var namespaces strings.Builder
	for _, pair := range []string{"office:office", "style:style", "fo:xsl-fo-compatible", "svg:svg-compatible", "text:text", "table:table", "draw:drawing", "presentation:presentation", "number:datastyle", "chart:chart", "form:form", "meta:meta", "of:of", "anim:animation"} {
		key, value, _ := strings.Cut(pair, ":")
		fmt.Fprintf(&namespaces, ` xmlns:%s="urn:oasis:names:tc:opendocument:xmlns:%s:1.0"`, key, value)
	}
	namespaces.WriteString(` xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:math="http://www.w3.org/1998/Math/MathML" xmlns:dc="http://purl.org/dc/elements/1.1/"`)
	data := fmt.Sprintf(`<office:document-content%s><office:automatic-styles>%s</office:automatic-styles><office:body><office:%s>%s</office:%s></office:body></office:document-content>`, namespaces.String(), styles, kind, body, kind)
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, part := range [][2]string{{"mimetype", "application/vnd.oasis.opendocument." + kind}, {"content.xml", data}} {
		w, e := z.Create(part[0])
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(part[1])); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}

func TestOpenDocumentComposition(t *testing.T) {
	font, err := os.ReadFile("testdata/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	var inputs []CompositionInput
	for _, format := range []string{"odt", "ods", "odp"} {
		data, err := os.ReadFile("testdata/office/sample." + format)
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, CompositionInput{Format: format, Data: data, Filename: "sample." + format})
	}
	converter := NewOfficeConverter(font, "")
	var output bytes.Buffer
	if _, err := converter.ComposeDocuments(t.Context(), inputs, "invoice", "A4", &output); err != nil {
		t.Fatal(err)
	}
	reader, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if reader.NumPages() != 2 {
		t.Fatalf("expected 4 source pages on 2 sheets, got %d", reader.NumPages())
	}
}

func TestOpenDocumentTypeAndCancellation(t *testing.T) {
	converter := NewOfficeConverter(goregular.TTF, "")
	data := odfTestFile(t, "ods", "<table:table/>", "")
	for _, format := range []string{".ODT", "odp", "odg", "ods.txt"} {
		_, err := converter.Convert(t.Context(), bytes.NewReader(data), int64(len(data)), io.Discard, format)
		if !errors.Is(err, ErrInvalidOfficeDocument) && !errors.Is(err, ErrUnsupportedOffice) {
			t.Errorf("%s: %v", format, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := converter.Convert(ctx, bytes.NewReader(data), int64(len(data)), io.Discard, "ods"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestOpenDocumentEmbeddedFonts(t *testing.T) {
	xml := `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" xmlns:xlink="http://www.w3.org/1999/xlink">
 <office:font-face-decls><style:font-face style:name="Alias" svg:font-family="'Go'"><svg:font-face-src><svg:font-face-uri xlink:href="Fonts/regular.ttf"/></svg:font-face-src></style:font-face></office:font-face-decls>
 <office:body><office:text/></office:body></office:document-content>`
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range map[string][]byte{"content.xml": []byte(xml), "Fonts/regular.ttf": goregular.TTF} {
		part, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	r := bytes.NewReader(b.Bytes())
	names, err := OfficeFontNames(t.Context(), b.Bytes(), OfficeOptions{Format: ".ODT"})
	if err != nil || len(names) != 1 || names[0] != "go" {
		t.Fatal(names, err)
	}
	files, err := checkedArchive(r, r.Size())
	if err != nil {
		t.Fatal(err)
	}
	doc, err := openODF(t.Context(), files, "odt", nil)
	if err != nil {
		t.Fatal(err)
	}
	l := &layout{}
	if err = l.loadODFFonts(doc, nil); err != nil {
		t.Fatal(err)
	}
	face := l.textFace("Alias", false, false)
	if _, ok := l.officeFace(face); !ok || face != l.textFace("Go", false, false) {
		t.Fatal("embedded font not resolved")
	}
	if (&layout{}).textFace("Alias", false, false) == face {
		t.Fatal("font leaked into another layout")
	}
}

func TestOfficeFontNamesFormatsAndCancellation(t *testing.T) {
	for _, format := range []string{"odt", "ods", "odp"} {
		data := odfTestFile(t, format, "", `<style:font-face style:name="Title" svg:font-family="'Example'"/><style:font-face style:name="Body"/>`)
		names, err := OfficeFontNames(t.Context(), data, OfficeOptions{Format: format})
		if err != nil || strings.Join(names, ",") != "example,body" {
			t.Fatalf("%s font families %v, %v", format, names, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := OfficeFontNames(ctx, []byte("invalid"), OfficeOptions{Format: "odt"}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancellation returned %v", err)
	}
	if _, err := OfficeFontNames(t.Context(), []byte("invalid"), OfficeOptions{Format: "txt"}); !errors.Is(err, ErrUnsupportedOffice) {
		t.Errorf("unsupported format returned %v", err)
	}
}
