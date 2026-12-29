package odf

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"strings"
	"testing"
)

const documentStart = `<o:document-content xmlns:o="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:t="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:s="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:f="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0">`
const officeText = `<o:body><o:text><t:p t:style-name="Child">one<t:s t:c="3"/>two<t:tab/><t:span>three</t:span><t:line-break/>four</t:p></o:text></o:body></o:document-content>`

type parts map[string]string

func (p parts) read(name string, limit int64) ([]byte, error) {
	value, ok := p[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	if int64(len(value)) > limit {
		return nil, ErrLimit
	}
	return []byte(value), nil
}
func TestNamespacedTextAndStyleCascade(t *testing.T) {
	styles := `<o:automatic-styles>
 <s:default-style s:family="paragraph"><s:paragraph-properties f:text-align="right"/></s:default-style>
 <s:style s:name="Base" s:family="paragraph"><s:text-properties f:color="#123456" f:font-size="10pt"/></s:style>
 <s:style s:name="Child" s:family="paragraph" s:parent-style-name="Base"><s:text-properties f:font-size="12pt"/></s:style>
 <s:style s:name="Child" s:family="text"><s:text-properties f:font-size="99pt"/></s:style>
 </o:automatic-styles>`
	d, err := Open(t.Context(), "odt", parts{"content.xml": documentStart + styles + officeText}.read, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := d.Body.Child("text:p")
	if got := n.Text(); got != "one   two\tthree\nfour" {
		t.Errorf("text %q", got)
	}
	p := d.Style(n)
	if p["fo:color"] != "#123456" || p["fo:font-size"] != "12pt" || p["fo:text-align"] != "right" {
		t.Fatal(p)
	}
	delete(p, "fo:color")
	if d.Style(n)["fo:color"] == "" {
		t.Fatal("modified shared style")
	}
}
func TestInvalidAndBoundedPackages(t *testing.T) {
	content := documentStart + officeText
	for name, p := range map[string]parts{
		"missing":   {},
		"spoof":     {"content.xml": strings.ReplaceAll(content, ns+"office:1.0", "unrelated")},
		"type":      {"mimetype": kinds["odp"].mime, "content.xml": content},
		"body":      {"content.xml": strings.ReplaceAll(content, "o:text", "o:presentation")},
		"styles":    {"content.xml": content, "styles.xml": "<bad/>"},
		"manifest":  {"content.xml": content, "META-INF/manifest.xml": "<bad/>"},
		"directive": {"content.xml": "<!DOCTYPE document>" + content},
		"roots":     {"content.xml": content + content},
		"bad xml":   {"content.xml": documentStart},
		"trailing":  {"content.xml": content + "extra"},
		"depth":     {"content.xml": documentStart + strings.Repeat("<o:body>", 128) + officeText},
		"spaces":    {"content.xml": strings.ReplaceAll(content, `t:c="3"`, `t:c="999999999"`)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Open(t.Context(), "odt", p.read, nil); err == nil {
				t.Fatal("accepted invalid package")
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Open(ctx, "odt", parts{"content.xml": content}.read, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
func TestPackageOnlyResources(t *testing.T) {
	p := parts{"content.xml": documentStart + officeText, "Pictures/one two.png": "picture", "Object 1/content.xml": documentStart + officeText}
	d, err := Open(t.Context(), "odt", p.read, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := &Node{Attr: map[string]string{"xlink:href": "./Pictures/one%20two.png"}}
	if b, err := d.Image(n); err != nil || string(b) != "picture" {
		t.Fatal(b, err)
	}
	for _, bad := range []string{"https://example.org/img", "file:///etc/passwd", "../one", "%2e%2e/one", "/absolute", "//host/path", "..\\picture", "data:image/png;base64,AA=="} {
		n.Attr["xlink:href"] = bad
		if _, err := resource(n); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	n.Attr["xlink:href"] = "./Object 1"
	n.Children = []*Node{{Name: "loext:p"}}
	obj, err := d.Object(n)
	if err != nil || obj.Name != "office:document-content" {
		t.Fatal(obj, err)
	}
}
func TestPoints(t *testing.T) {
	for _, v := range []string{"2.54cm", "25.4mm", "1in", "6pc", "72pt", "96px"} {
		if math.Abs(Points(v, -1)-72) > .001 {
			t.Error(v)
		}
	}
	for _, v := range []string{"NaNpt", "Infcm", "10%", "1e999in", "", "42abc"} {
		if Points(v, -1) != -1 {
			t.Error(v)
		}
	}
}
func FuzzOpen(f *testing.F) {
	f.Add(documentStart + officeText)
	f.Add("<malformed")
	f.Fuzz(func(t *testing.T, xml string) {
		d, err := Open(t.Context(), "odt", parts{"content.xml": xml}.read, nil)
		if err == nil {
			d.Body.Text()
			d.Style(d.Body)
		}
	})
}

func TestIndentedBinaryData(t *testing.T) {
	d := Document{}
	img := &Node{Children: []*Node{{Name: "office:binary-data", Children: []*Node{{Value: "\n  YWJj\n\tZA==  \n"}}}}}
	if data, err := d.Image(img); err != nil || string(data) != "abcd" {
		t.Fatal(data, err)
	}
}
