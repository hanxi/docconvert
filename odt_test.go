package docconvert

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/hanxi/docconvert/internal/legacydoc"
	"golang.org/x/image/font/gofont/goregular"
)

func odtPDF(t *testing.T, data []byte) ([]string, []byte, []OfficeWarning) {
	t.Helper()
	var out bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	warnings, err := converter.ConvertNamed(t.Context(), bytes.NewReader(data), int64(len(data)), &out, ".ODT", "folder/report.odt")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := pdf.Open(t.Context(), bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	pages := make([]string, doc.NumPages())
	for i := range pages {
		page, err := doc.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		text, err := page.Text(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		pages[i] = text.Text
	}
	return pages, out.Bytes(), warnings
}

func TestODTWriterFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/office/sample.odt")
	if err != nil {
		t.Fatal(err)
	}
	pages, _, _ := odtPDF(t, data)
	if len(pages) != 1 {
		t.Fatalf("expected one page, got %d", len(pages))
	}
	for _, v := range []string{"OpenDocument", "report", "Hello", "Paper", "Ink", "Total", "15"} {
		if !strings.Contains(pages[0], v) {
			t.Errorf("missing %q in %q", v, pages[0])
		}
	}
}

func TestODTStoriesAndFields(t *testing.T) {
	data := odfTestFile(t, "odt", `
  <text:h text:outline-level="1">Welcome</text:h>
  <text:p>A<text:s text:c="3"/>B<text:line-break/>Body<text:span text:style-name="strong">Bold</text:span>
  <text:note text:note-class="footnote"><text:note-citation>1</text:note-citation><text:note-body><text:p>Footnote</text:p></text:note-body></text:note>
  </text:p>
  <text:p text:style-name="new">Second<text:tab/>Sheet</text:p>
  <text:p><text:file-name/> <text:a xlink:href="https://example.org/path">Visit</text:a><text:a xlink:href="file:///local">External</text:a></text:p>
  <text:tracked-changes><text:changed-region><text:deletion><text:p>Deleted</text:p></text:deletion></text:changed-region></text:tracked-changes>
  <text:section text:display="none"><text:p>Hidden</text:p></text:section>
  <text:p>Content<office:annotation><text:p>Review</text:p></office:annotation></text:p>`, `
  <style:style style:name="strong" style:family="text"><style:text-properties fo:font-weight="bold" fo:color="#334477"/></style:style>
  <style:style style:name="new" style:family="paragraph"><style:paragraph-properties fo:break-before="page"/></style:style>
  <style:page-layout style:name="p"><style:page-layout-properties fo:page-width="8in" fo:page-height="11in" fo:margin="1in"/></style:page-layout>
  <style:master-page style:name="m" style:page-layout-name="p"><style:header><text:p>Chapter</text:p></style:header>
  <style:footer><text:p>Page <text:page-number/> of <text:page-count/></text:p></style:footer></style:master-page>`)
	pages, raw, _ := odtPDF(t, data)
	if len(pages) != 2 {
		t.Fatalf("page count %d, text %+v", len(pages), pages)
	}
	for i, expected := range [][]string{{"Welcome", "Body", "Bold", "Footnote", "Chapter", "Page 1 of 2"}, {"Second", "Sheet", "Visit", "report.odt", "Content", "Chapter", "Page 2 of 2"}} {
		for _, v := range expected {
			if !strings.Contains(pages[i], v) {
				t.Errorf("page %d missing %q in %q", i, v, pages[i])
			}
		}
	}
	for _, v := range []string{"Deleted", "Review", "Hidden", "folder/"} {
		if strings.Contains(strings.Join(pages, ""), v) {
			t.Errorf("unexpected %q", v)
		}
	}
	if !bytes.Contains(raw, []byte("https://example.org/path")) || bytes.Contains(raw, []byte("file:///local")) {
		t.Error("unexpected link annotations")
	}
}

func TestODTListsAndTable(t *testing.T) {
	data := odfTestFile(t, "odt", `
 <text:list text:style-name="L">
   <text:list-item><text:p>First</text:p></text:list-item><text:list-item><text:p>Second</text:p></text:list-item>
 </text:list>
 <table:table><table:table-column table:number-columns-repeated="3"/>
 <table:table-header-rows><table:table-row>
 <table:table-cell table:number-columns-spanned="2" table:style-name="bg"><text:p>Merged</text:p></table:table-cell>
 <table:covered-table-cell/><table:table-cell office:value="89"/>
 </table:table-row></table:table-header-rows>
 <table:table-row table:number-rows-repeated="2"><table:table-cell table:number-columns-repeated="3"><text:p>Again</text:p></table:table-cell></table:table-row>
 <table:table-row><table:table-cell>
   <table:table><table:table-row><table:table-cell><text:p>Nested</text:p></table:table-cell></table:table-row></table:table>
 </table:table-cell></table:table-row>
 </table:table>`, `
 <text:list-style style:name="L"><text:list-level-style-number text:level="1" style:num-format="I" style:num-suffix="." text:start-value="3"/></text:list-style>
 <style:style style:name="bg" style:family="table-cell"><style:table-cell-properties fo:background-color="#dddddd" fo:border="1pt solid #0000ff"/></style:style>`)
	pages, _, _ := odtPDF(t, data)
	for _, v := range []string{"III.", "IV.", "First", "Second", "Merged", "89", "Nested"} {
		if len(pages) != 1 || !strings.Contains(pages[0], v) {
			t.Fatalf("missing %q in %q", v, pages)
		}
	}
	if strings.Count(pages[0], "Again") != 6 {
		t.Fatalf("incorrect cell expansion %q", pages)
	}
}

func TestODTImagesAndFormula(t *testing.T) {
	var imageData bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 10, 12))
	img.Set(0, 0, color.Black)
	if err := png.Encode(&imageData, img); err != nil {
		t.Fatal(err)
	}
	data := odfTestFile(t, "odt", `
 <text:p>Inline<draw:frame text:anchor-type="as-char" svg:width="1in" svg:height="1cm"><draw:image><office:binary-data>`+base64.StdEncoding.EncodeToString(imageData.Bytes())+`</office:binary-data></draw:image></draw:frame></text:p>
 <text:p>Blocked<draw:frame><draw:image xlink:href="https://example.org/image.png"/></draw:frame></text:p>
 <text:p>Formula<draw:frame svg:width="42pt" svg:height="20pt"><draw:object><math:math><math:mfrac><math:mi>abc</math:mi><math:msup><math:mi>x</math:mi><math:mn>2</math:mn></math:msup></math:mfrac></math:math></draw:object></draw:frame></text:p>`, "")
	pages, raw, warnings := odtPDF(t, data)
	if !slices.Contains(warnings, OfficeExternalImages) || !bytes.Contains(raw, []byte("/Image")) || len(pages) != 1 || !strings.Contains(pages[0], "abc") {
		t.Fatalf("image/formula text %q, warnings %q", pages, warnings)
	}
}

func TestODTRejectOverflows(t *testing.T) {
	for _, body := range []string{
		`<text:p><text:s text:c="99999999999"/></text:p>`,
		`<table:table><table:table-column table:number-columns-repeated="99999999"/></table:table>`,
		`<table:table><table:table-row table:number-rows-repeated="50001"><table:table-cell/></table:table-row></table:table>`,
		`<table:table><table:table-row><table:table-cell table:number-columns-spanned="1000"/></table:table-row></table:table>`,
	} {
		data := odfTestFile(t, "odt", body, "")
		_, err := NewOfficeConverter(goregular.TTF, "").Convert(t.Context(), bytes.NewReader(data), int64(len(data)), new(bytes.Buffer), "odt")
		if !errors.Is(err, ErrOfficeTooLarge) {
			t.Fatalf("%q expected limits error, got %v", body, err)
		}
	}
}

func TestODTLongTableRowBreaksAndRepeatsHeading(t *testing.T) {
	const line = "<text:p>RepeatedLine</text:p>"
	data := odfTestFile(t, "odt", `<table:table>
  <table:table-column table:number-columns-repeated="2"/>
  <table:table-header-rows>
   <table:table-row>
    <table:table-cell><text:p>ColumnHeader</text:p></table:table-cell>
    <table:table-cell><text:p>Notes</text:p></table:table-cell>
   </table:table-row>
  </table:table-header-rows>
  <table:table-row>
   <table:table-cell>`+strings.Repeat(line, 135)+`</table:table-cell>
   <table:table-cell><text:p>OnceOnly</text:p></table:table-cell>
  </table:table-row>
  </table:table>`, "")
	pages, _, _ := odtPDF(t, data)
	if len(pages) < 3 {
		t.Fatalf("only %d pages", len(pages))
	}
	for i, page := range pages {
		if strings.Count(page, "ColumnHeader") != 1 || !strings.Contains(page, "RepeatedLine") {
			t.Errorf("page %d lost heading or row %q", i, page)
		}
	}
	content := strings.Join(pages, "")
	if n := strings.Count(content, "RepeatedLine"); n != 135 || strings.Count(content, "OnceOnly") != 1 {
		t.Fatalf("split row content duplicated or lost, have %d lines", n)
	}
}

func TestODTTableNoteAndNegativeInset(t *testing.T) {
	data := odfTestFile(t, "odt", `<table:table table:style-name="Inset"><table:table-row>
 <table:table-cell><text:p>Year<text:note text:note-class="footnote">
 <text:note-citation>1</text:note-citation><text:note-body><text:p>Source</text:p></text:note-body>
 </text:note></text:p></table:table-cell></table:table-row></table:table>`,
		`<style:style style:name="Inset" style:family="table"><style:table-properties fo:margin-left="-0.075in"/></style:style>`)
	pages, _, _ := odtPDF(t, data)
	if len(pages) != 1 || !strings.Contains(pages[0], "Source") || !strings.Contains(pages[0], "Year") || strings.Count(pages[0], "1") != 2 {
		t.Fatal(pages)
	}
}

func TestODTBulletAndOverrides(t *testing.T) {
	data := odfTestFile(t, "odt", `<text:list text:style-name="A">
 <text:list-item><text:p>Alpha</text:p></text:list-item>
 <text:list-item text:style-override="B"><text:p>Beta</text:p></text:list-item>
 </text:list>`,
		`<text:list-style style:name="A"><text:list-level-style-bullet text:level="1" text:bullet-char="&#xf0b7;" style:num-suffix="&#xf0b7;"/></text:list-style>
 <text:list-style style:name="B"><text:list-level-style-number text:level="1" style:num-format="A" style:num-suffix=")"/></text:list-style>`)
	pages, _, warnings := odtPDF(t, data)
	if len(pages) != 1 || strings.Count(pages[0], "•") != 1 || !strings.Contains(pages[0], "B)") || slices.Contains(warnings, OfficeMissingGlyphs) {
		t.Fatalf("text %v warnings %v", pages, warnings)
	}
}

func TestODTBookmarksAndMasterPage(t *testing.T) {
	data := odfTestFile(t, "odt", `
  <text:p><text:a xlink:href="#ref">Jump</text:a><text:a xlink:href="#missing">Missing</text:a></text:p>
  <text:p><text:hidden-paragraph text:is-hidden="true"/>Confidential</text:p>
  <text:p text:style-name="Next"><text:bookmark-start text:name="ref"/>Destination<text:bookmark-end text:name="ref"/></text:p>`, `
  <style:style style:name="Next" style:family="paragraph"><style:paragraph-properties fo:break-before="page"/></style:style>
  <style:page-layout style:name="layout"><style:page-layout-properties fo:page-width="432pt" fo:page-height="300pt" fo:background-color="#eeeeee" fo:margin="24pt"/></style:page-layout>
  <style:master-page style:name="Standard" style:page-layout-name="layout"/>`)
	pages, raw, _ := odtPDF(t, data)
	if len(pages) != 2 || !strings.Contains(pages[1], "Destination") || strings.Contains(pages[0], "Confidential") {
		t.Fatalf("%q", pages)
	}
	if bytes.Count(raw, []byte("/Dest [")) != 1 {
		t.Error("missing or extra hyperlink destination")
	}
}

func TestODTColumns(t *testing.T) {
	data := odfTestFile(t, "odt", `<text:p>Introduction</text:p><text:section text:style-name="Columns">
 <text:p>Left</text:p><text:p text:style-name="Next">Right</text:p>
 </text:section><text:p>Conclusion</text:p>`, `
 <style:style style:name="Columns" style:family="section"><style:section-properties><style:columns fo:column-count="2" fo:column-gap="12pt"/></style:section-properties></style:style>
 <style:style style:name="Next" style:family="paragraph"><style:paragraph-properties fo:break-before="column"/></style:style>`)
	pages, _, _ := odtPDF(t, data)
	if len(pages) != 1 || !strings.Contains(pages[0], "Left") || !strings.Contains(pages[0], "Right") || !strings.Contains(pages[0], "Conclusion") {
		t.Fatalf("%q", pages)
	}
}

func TestODTStylesAndEmptyScript(t *testing.T) {
	data := odfTestFile(t, "odt", `<text:p text:style-name="Base"><text:span text:style-name="Small">content</text:span><text:span text:style-name="Invisible">Hidden</text:span></text:p>`,
		`<style:style style:name="Base" style:family="paragraph"><style:text-properties fo:font-size="16pt" fo:text-transform="uppercase"/></style:style>
 <style:style style:name="Small" style:family="text"><style:text-properties style:text-position=" " fo:font-size="75%"/></style:style>
 <style:style style:name="Invisible" style:family="text"><style:text-properties text:display="none"/></style:style>`)
	pages, _, _ := odtPDF(t, data)
	if len(pages) != 1 || !strings.Contains(pages[0], "CONTENT") || strings.Contains(pages[0], "HIDDEN") {
		t.Fatalf("%q", pages)
	}
}

func TestODTMixedScriptsKeepUTF8Offsets(t *testing.T) {
	reader := odtReader{l: &layout{}, budget: maxText}
	normal := legacydoc.FontSizeRun{Size: 11}
	eastAsian := reader.asianRun(map[string]string{"style:font-weight-asian": "bold", "style:font-size-asian": "15pt"}, normal)
	para := odtParagraph{odtReader: &reader, block: new(legacydoc.Block)}
	if err := para.writeText("A汉字。B", normal, eastAsian); err != nil {
		t.Fatal(err)
	}
	runs := para.block.FontSizes
	if len(runs) != 3 || runs[0].End != 1 || runs[1].End != len("A汉字。") || runs[2].End != len("A汉字。B") || !runs[1].Face.Bold() || runs[1].Size != 15 || runs[2].Size != 11 {
		t.Fatalf("mixed runs %+v", runs)
	}
}

func TestODTRepeatedCellsShareTextLimit(t *testing.T) {
	data := odfTestFile(t, "odt", `<table:table><table:table-row table:number-rows-repeated="1000">
 <table:table-cell office:string-value="`+strings.Repeat("x", 5000)+`"/>
 </table:table-row></table:table>`, "")
	_, err := NewOfficeConverter(goregular.TTF, "").Convert(t.Context(), bytes.NewReader(data), int64(len(data)), new(bytes.Buffer), "odt")
	if !errors.Is(err, ErrOfficeTooLarge) {
		t.Fatalf("expected text limit, got %v", err)
	}
}

func TestODTMathFencesAndInvisibleSpacing(t *testing.T) {
	data := odfTestFile(t, "odt", `<text:p><draw:frame svg:width="200pt" svg:height="24pt"><draw:object>
	<math:math><math:mfenced open="[" close="" separators="; |">
	<math:mi>a</math:mi><math:mi>b</math:mi><math:mi>c</math:mi><math:mi>d</math:mi></math:mfenced>
	<math:mphantom><math:mi>secret</math:mi></math:mphantom>
	<math:mfenced><math:mn>4</math:mn><math:mn>5</math:mn></math:mfenced></math:math>
	</draw:object></draw:frame></text:p>`, "")
	pages, _, _ := odtPDF(t, data)
	if got := strings.Join(strings.Fields(strings.Join(pages, "")), ""); got != "[a;b|c|d(4,5)" {
		t.Fatalf("fences, separators and phantom text %q", got)
	}
	if mathLength("1.5em", 2) != 3 || mathLength("3ex", 2) != 3 || mathLength("6pt", 2) != .5 {
		t.Error("math space did not respect font-relative and absolute units")
	}
}

func TestODTMathMatrixColumnAlignment(t *testing.T) {
	rows := []mathBox{
		{parts: []mathBox{{w: 1}, {w: 3}}, up: 1, down: .2},
		{parts: []mathBox{{w: 5}, {w: 1}}, up: 1, down: .2},
		{parts: []mathBox{{w: 1}}, up: 1, down: .2},
	}
	table := mathTable(rows, 1)
	if table.w != 8.75 || len(table.parts) != 3 {
		t.Fatalf("matrix geometry %#v", table)
	}
	for i, row := range table.parts {
		for j, cell := range row.parts {
			if got := cell.x + cell.w/2; got != []float64{2.5, 7.25}[j] {
				t.Errorf("matrix row %d column %d centered at %v", i, j, got)
			}
		}
	}
}
