package docconvert

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"golang.org/x/image/font/gofont/goregular"
)

func convertODPTest(t *testing.T, data []byte, options ODFOptions) ([]byte, []OfficeWarning) {
	t.Helper()
	var out bytes.Buffer
	c := NewOfficeConverter(goregular.TTF, "")
	warnings, _, err := c.ConvertWithOptions(t.Context(), bytes.NewReader(data), int64(len(data)), &out, OfficeOptions{Format: ".ODP", ODF: options})
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes(), warnings
}

func odpPageText(t *testing.T, data []byte) []string {
	t.Helper()
	doc, err := pdf.Open(t.Context(), bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	texts := make([]string, doc.NumPages())
	for i := range texts {
		page, err := doc.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		text, err := page.Text(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		texts[i] = strings.Join(strings.Fields(text.Text), "")
	}
	return texts
}

func TestODPRealFixture(t *testing.T) {
	in, err := os.ReadFile("testdata/office/sample.odp")
	if err != nil {
		t.Fatal(err)
	}
	out, _ := convertODPTest(t, in, ODFOptions{})
	pages := odpPageText(t, out)
	if len(pages) != 2 || !strings.Contains(pages[0], "OpenDocumentslides") || !strings.Contains(pages[1], "Secondpage") {
		t.Fatalf("pages %q", pages)
	}
}

func TestODPVisibilityNotesAndMaster(t *testing.T) {
	const styles = `<style:style style:name="normal" style:family="drawing-page"><style:drawing-page-properties presentation:display-footer="true"/></style:style>
 <style:style style:name="hidden" style:family="drawing-page"><style:drawing-page-properties presentation:visibility="hidden"/></style:style>
 <style:master-page style:name="m">
  <draw:frame presentation:class="title" svg:width="300pt" svg:height="40pt"><draw:text-box><text:p>MasterPlaceholder</text:p></draw:text-box></draw:frame>
  <draw:frame presentation:class="footer" svg:width="300pt" svg:height="40pt" svg:y="180pt"><draw:text-box><text:p><presentation:footer/></text:p></draw:text-box></draw:frame>
 </style:master-page>`
	const body = `<presentation:footer-decl presentation:name="footer">PrintedFooter</presentation:footer-decl>
 <draw:page draw:style-name="hidden"><draw:frame svg:width="300pt" svg:height="50pt"><draw:text-box><text:p>Secret</text:p></draw:text-box></draw:frame></draw:page>
 <draw:page draw:style-name="normal" draw:master-page-name="m" presentation:use-footer-name="footer">
  <draw:frame svg:width="300pt" svg:height="50pt"><draw:text-box><text:p>Page<text:page-number>1</text:page-number></text:p></draw:text-box></draw:frame>
  <draw:frame svg:width="300pt" svg:height="50pt" presentation:placeholder="true"><draw:text-box><text:p>Template</text:p></draw:text-box></draw:frame>
  <presentation:notes><draw:frame svg:width="300pt" svg:height="40pt"><draw:text-box><text:p>Speaker<text:page-number/></text:p></draw:text-box></draw:frame></presentation:notes>
 </draw:page>`
	data := odfTestFile(t, "odp", body, styles)
	for _, opts := range []ODFOptions{{}, {IncludeNotes: true}, {IncludeHiddenSlides: true}, {IncludeHiddenSlides: true, IncludeNotes: true}} {
		out, _ := convertODPTest(t, data, opts)
		pages := odpPageText(t, out)
		index, count := 0, 1
		if opts.IncludeHiddenSlides {
			index++
			count++
		}
		if opts.IncludeNotes {
			count++
		}
		if len(pages) != count {
			t.Fatalf("%+v pages %q", opts, pages)
		}
		if index == 1 && pages[0] != "Secret" {
			t.Fatalf("hidden page %q", pages)
		}
		if opts.IncludeNotes && pages[count-1] != "Speaker2" {
			t.Fatalf("notes %q", pages)
		}
		visible := pages[index]
		if !strings.Contains(visible, "Page2") || !strings.Contains(visible, "PrintedFooter") || strings.Contains(visible, "Placeholder") || strings.Contains(visible, "Template") {
			t.Fatalf("page %q", visible)
		}
	}
}

func TestODPShapesMasterBackgroundAndSVG(t *testing.T) {
	svg := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><rect width="20" height="20" fill="#00ff00"/></svg>`))
	styles := `<style:page-layout style:name="p"><style:page-layout-properties fo:page-width="200pt" fo:page-height="100pt"/></style:page-layout>
 <style:master-page style:name="m" style:page-layout-name="p" draw:style-name="bg"/>
 <style:style style:name="bg" style:family="drawing-page"><style:drawing-page-properties draw:fill="solid" draw:fill-color="#112233"/></style:style>
 <style:style style:name="red" style:family="graphic"><style:graphic-properties draw:fill="solid" draw:fill-color="#ff0000"/></style:style>
 <style:style style:name="blue" style:family="graphic"><style:graphic-properties draw:fill="solid" draw:fill-color="#0000ff"/></style:style>`
	source := odfTestFile(t, "odp", `<draw:page draw:master-page-name="m">
 <draw:g draw:transform="translate(20pt 10pt)">
  <draw:ellipse draw:style-name="blue" draw:z-index="2" svg:x="10pt" svg:y="10pt" svg:width="40pt" svg:height="40pt"/>
  <draw:rect draw:style-name="red" draw:z-index="1" svg:width="70pt" svg:height="70pt"/>
 </draw:g>
 <draw:frame svg:x="100pt" svg:y="10pt" svg:width="40pt" svg:height="40pt"><draw:image><office:binary-data>`+svg+`</office:binary-data></draw:image></draw:frame>
 <draw:path draw:style-name="red" svg:x="150pt" svg:y="10pt" svg:width="40pt" svg:height="40pt" svg:viewBox="0 0 50 50" svg:d="M0 0 L50 0 L0 50 Z"/>
 <draw:frame svg:x="130pt" svg:y="70pt" svg:width="40pt" svg:height="20pt"><draw:image xlink:href="https://example.invalid/external.png"/></draw:frame>
 </draw:page>`, styles)
	out, warnings := convertODPTest(t, source, ODFOptions{})
	if !slices.Contains(warnings, OfficeExternalImages) {
		t.Fatal("external image without warning")
	}
	var b bytes.Buffer
	if _, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(out), int64(len(out)), &b, 1, 72); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 200 || img.Bounds().Dy() != 100 {
		t.Fatal(img.Bounds())
	}
	for _, test := range []struct {
		x, y int
		want color.RGBA
	}{
		{5, 5, color.RGBA{17, 34, 51, 255}},
		{25, 15, color.RGBA{255, 0, 0, 255}},
		{50, 40, color.RGBA{0, 0, 255, 255}},
		{120, 30, color.RGBA{0, 255, 0, 255}},
		{155, 15, color.RGBA{255, 0, 0, 255}},
		{185, 45, color.RGBA{17, 34, 51, 255}},
	} {
		// gopdf serializes RGB components as rounded decimal fractions.
		got := color.RGBAModel.Convert(img.At(test.x, test.y)).(color.RGBA)
		if max(math.Abs(float64(got.R)-float64(test.want.R)), math.Abs(float64(got.G)-float64(test.want.G)), math.Abs(float64(got.B)-float64(test.want.B))) > 1 {
			t.Errorf("color at (%d,%d) %v, want %v", test.x, test.y, got, test.want)
		}
	}
}

func TestODPStyledListAndTable(t *testing.T) {
	styles := `<style:style style:family="text" style:name="strong"><style:text-properties fo:font-weight="bold" fo:font-size="21pt" style:text-underline-style="solid"/></style:style>
 <text:list-style style:name="n"><text:list-level-style-number text:level="1" style:num-format="1" style:num-suffix="." text:start-value="3"/></text:list-style>`
	body := `<draw:page>
 <draw:frame svg:width="500pt" svg:height="100pt"><draw:text-box><text:list text:style-name="n">
 <text:list-item><text:p>Alpha<text:span text:style-name="strong">Beta</text:span></text:p></text:list-item>
 <text:list-item><text:p>Gamma</text:p></text:list-item></text:list></draw:text-box></draw:frame>
 <draw:frame svg:y="200pt" svg:width="320pt" svg:height="130pt"><table:table>
 <table:table-column table:number-columns-repeated="2"/>
 <table:table-row><table:table-cell table:number-columns-spanned="2"><text:p>Heading</text:p></table:table-cell><table:covered-table-cell><text:p>NotPrinted</text:p></table:covered-table-cell></table:table-row>
 <table:table-row table:number-rows-repeated="2"><table:table-cell table:number-columns-repeated="2"><text:p>Item</text:p></table:table-cell></table:table-row>
 </table:table></draw:frame></draw:page>`
	out, _ := convertODPTest(t, odfTestFile(t, "odp", body, styles), ODFOptions{})
	text := odpPageText(t, out)[0]
	for _, part := range []string{"3.AlphaBeta", "4.Gamma", "Heading"} {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q in %q", part, text)
		}
	}
	if strings.Count(text, "Item") != 4 || strings.Contains(text, "NotPrinted") {
		t.Errorf("table %q", text)
	}
}

func TestODPGeometryAndResourceLimits(t *testing.T) {
	m, err := odpTransform("rotate(90deg) translate (2.54cm 1in)")
	if err != nil {
		t.Fatal(err)
	}
	x, y := m.Apply(10, 0)
	if math.Abs(x-72) > 1e-5 || math.Abs(y-62) > 1e-5 {
		t.Fatalf("transformed point (%g,%g)", x, y)
	}
	c := NewOfficeConverter(goregular.TTF, "")
	for _, test := range []struct {
		body string
		want error
	}{
		{`<draw:page presentation:visibility="hidden"/>`, ErrInvalidOfficeDocument},
		{`<draw:page><draw:g draw:transform="scale(NaN)"/></draw:page>`, ErrInvalidOfficeDocument},
		{`<draw:page><draw:frame svg:width="100pt" svg:height="50pt"><table:table><table:table-row table:number-rows-repeated="999999999"/></table:table></draw:frame></draw:page>`, ErrOfficeTooLarge},
		{`<draw:page>` + strings.Repeat("<draw:g>", 34) + strings.Repeat("</draw:g>", 34) + `</draw:page>`, ErrOfficeTooLarge},
		{strings.Repeat("<draw:page/>", maxPages+1), ErrOfficeTooLarge},
	} {
		source := odfTestFile(t, "odp", test.body, "")
		_, err := c.Convert(t.Context(), bytes.NewReader(source), int64(len(source)), io.Discard, "odp")
		if !errors.Is(err, test.want) {
			t.Errorf("got %v, want %v", err, test.want)
		}
	}
}

func TestODPPrintableControlsAndHyperlinks(t *testing.T) {
	data := odfTestFile(t, "odp", `
 <draw:page draw:name="First">
 <office:forms><form:form>
   <form:checkbox xml:id="one" form:label="Checked" form:current-state="checked"/>
   <form:text xml:id="two" form:current-value="Current" form:value="Original"/>
   <form:password xml:id="three" form:current-value="HiddenValue"/>
 </form:form></office:forms>
 <draw:control draw:control="one" svg:width="100pt" svg:height="20pt"/>
 <draw:control draw:control="two" svg:y="30pt" svg:width="100pt" svg:height="20pt"/>
 <draw:control draw:control="three" svg:y="60pt" svg:width="100pt" svg:height="20pt"/>
 <draw:frame svg:y="100pt" svg:width="300pt" svg:height="80pt"><draw:text-box>
 <text:p><text:a xlink:href="https://example.invalid/resource">ShowLink</text:a> <text:a xlink:href="#Second">Next</text:a></text:p>
 <text:p><text:a xlink:href="file:///not-used">File</text:a> <text:a xlink:href="javascript:ignored">Script</text:a></text:p>
 </draw:text-box></draw:frame></draw:page><draw:page draw:name="Second"/>`, "")
	out, _ := convertODPTest(t, data, ODFOptions{})
	text := odpPageText(t, out)[0]
	for _, part := range []string{"Checked", "Current", "ShowLink", "Next", "File", "Script"} {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q from %q", part, text)
		}
	}
	if strings.Contains(text, "Original") || strings.Contains(text, "HiddenValue") {
		t.Errorf("private value visible: %q", text)
	}
	for _, uri := range []string{"file:///not-used", "javascript:ignored"} {
		if bytes.Contains(out, []byte(uri)) {
			t.Errorf("unsafe URI %s emitted", uri)
		}
	}
	if !bytes.Contains(out, []byte("https://example.invalid/resource")) || !bytes.Contains(out, []byte("/Dest [")) {
		t.Error("missing PDF link")
	}
}

func TestODPPhysicalCropDimensions(t *testing.T) {
	bounds := image.Rect(0, 0, 200, 100)
	cases := []struct {
		data []byte
		w, h float64
	}{
		{nil, 150, 75},
		{[]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x09pHYs\x00\x00\x0b\x13\x00\x00\x0b\x13\x01\x00\x00\x00\x00"), 200, 100},
		{[]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00\x01\x02\x01\x00\x90\x00\x90"), 100, 50},
	}
	for _, c := range cases {
		w, h := odpImageSize(c.data, bounds)
		if math.Abs(w-c.w) > .05 || math.Abs(h-c.h) > .05 {
			t.Errorf("image size %g x %g, expected %g x %g", w, h, c.w, c.h)
		}
	}
}

func TestODPRejectsActiveImageContent(t *testing.T) {
	l := &layout{ctx: t.Context()}
	for _, item := range []string{
		`<script>untrusted()</script>`,
		`<image href="https://example.invalid/picture"/>`,
		`<use href="#loop" id="loop"/>`,
		`<foreignObject/>`,
	} {
		data := []byte(`<svg viewBox="0 0 20 20"><rect width="20" height="20"/>` + item + `</svg>`)
		if _, err := l.odfPicture(data); !errors.Is(err, ErrInvalidOfficeImage) {
			t.Errorf("item %s: %v", item, err)
		}
	}
}

func TestODPNotesThumbnail(t *testing.T) {
	data := odfTestFile(t, "odp", `<draw:page><draw:rect draw:style-name="green" svg:width="200pt" svg:height="180pt"/>
 <presentation:notes>
 <draw:page-thumbnail svg:width="350pt" svg:height="240pt" svg:x="30pt" svg:y="20pt"/>
 <draw:frame svg:y="300pt" svg:width="500pt" svg:height="80pt"><draw:text-box><text:p>Talk</text:p></draw:text-box></draw:frame>
 </presentation:notes></draw:page>`, `<style:style style:name="green" style:family="graphic"><style:graphic-properties draw:fill="solid" draw:fill-color="#00ff00"/></style:style>`)
	out, _ := convertODPTest(t, data, ODFOptions{IncludeNotes: true})
	pages := odpPageText(t, out)
	if len(pages) != 2 || pages[1] != "Talk" {
		t.Fatalf("pages %q", pages)
	}
	var b bytes.Buffer
	if _, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(out), int64(len(out)), &b, 2, 72); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	r, g, blue, _ := img.At(45, 40).RGBA()
	if r != 0 || g != 65535 || blue != 0 {
		t.Errorf("thumbnail color got %d %d %d", r, g, blue)
	}
}
