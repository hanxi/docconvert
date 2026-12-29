package docconvert

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/F31/go-pdf"
	"golang.org/x/image/font/gofont/goregular"
)

func odsTestPDF(t *testing.T, body, styles string) (*pdf.Document, []OfficeWarning) {
	t.Helper()
	src := odfTestFile(t, "ods", body, styles)
	var dst bytes.Buffer
	w, err := NewOfficeConverter(goregular.TTF, "").Convert(t.Context(), bytes.NewReader(src), int64(len(src)), &dst, "ods")
	if err != nil {
		t.Fatal(err)
	}
	r, err := pdf.Open(t.Context(), bytes.NewReader(dst.Bytes()), int64(dst.Len()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r, w
}
func odsPDFText(t *testing.T, body, styles string) ([]string, []OfficeWarning) {
	t.Helper()
	r, w := odsTestPDF(t, body, styles)
	var results []string
	for i := range r.NumPages() {
		page, err := r.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		content, err := page.Text(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		results = append(results, content.Text)
	}
	return results, w
}

func TestODSRepeatedCellsAndPrintRanges(t *testing.T) {
	const styles = `<style:style style:name="headline" style:family="table-cell">
		<style:table-cell-properties fo:background-color="#98bed3" fo:border="0.5pt solid #000000"/>
		<style:text-properties fo:font-weight="bold" fo:font-size="9pt"/>
	</style:style>`
	p, _ := odsPDFText(t, `<table:table table:name="First tab" table:print-ranges="'First tab'.A1:'First tab'.D5 'First tab'.A6:'First tab'.A6">
		<table:table-column table:number-columns-repeated="3"/><table:table-column table:visibility="collapse"/>
		<table:table-row><table:table-cell table:number-columns-spanned="3" table:style-name="headline"><text:p>Headline</text:p></table:table-cell>
			<table:covered-table-cell table:number-columns-repeated="2"/>
			<table:table-cell><text:p>SECRET</text:p></table:table-cell>
		</table:table-row>
		<table:table-row table:number-rows-repeated="3"><table:table-cell table:number-columns-repeated="3"><text:p>Alpha</text:p></table:table-cell></table:table-row>
		<table:table-row table:visibility="filter"><table:table-cell><text:p>HIDDEN</text:p></table:table-cell></table:table-row>
		<table:table-row><table:table-cell><text:p>Beta</text:p></table:table-cell><table:table-cell><text:p>OMITTED</text:p></table:table-cell></table:table-row>
		<table:table-row table:number-rows-repeated="1048570"><table:table-cell table:number-columns-repeated="16384"/></table:table-row>
	</table:table>`, styles)
	if len(p) != 2 || strings.Count(p[0], "Alpha") != 9 || !strings.Contains(p[0], "Headline") || !strings.Contains(p[1], "Beta") {
		t.Fatalf("unexpected print areas %q", p)
	}
	for _, secret := range []string{"SECRET", "HIDDEN", "OMITTED"} {
		if strings.Contains(strings.Join(p, ""), secret) {
			t.Errorf("printed %s", secret)
		}
	}
}

func TestODSFormulaAndStyles(t *testing.T) {
	styles := `<number:number-style style:name="price"><number:number number:decimal-places="2" number:grouping="true"/></number:number-style>
	<style:style style:name="amount" style:family="table-cell" style:data-style-name="price"/>
	<style:style style:name="private" style:family="table"><style:table-properties table:display="false"/></style:style>`
	p, w := odsPDFText(t, `<table:table table:name="Output">
		<table:table-row>
			<table:table-cell table:style-name="amount" table:formula="of:=SUM(['Hidden values'.A1:.A2])*2" office:value-type="float" office:value="9"><text:p>STALE</text:p></table:table-cell>
			<table:table-cell table:formula="of:=IF([.A1]&gt;1000;&quot;Correct&quot;;&quot;Wrong&quot;)"/>
		</table:table-row>
		<table:table-row>
			<table:table-cell table:formula="of:=MAX(Data)+SUM(Data)"/>
			<table:table-cell table:formula="of:=CUSTOM()" office:value-type="float" office:value="9701"><text:p>Cached</text:p></table:table-cell>
		</table:table-row>
	</table:table>
	<table:table table:name="Hidden values" table:style-name="private">
		<table:table-row><table:table-cell office:value-type="float" office:value="500"/></table:table-row>
		<table:table-row><table:table-cell office:value-type="float" office:value="230"/><table:table-cell><text:p>Private</text:p></table:table-cell></table:table-row>
	</table:table><table:named-expressions><table:named-range table:name="Data" table:cell-range-address="'Hidden values'.A1:.A2"/></table:named-expressions>`, styles)
	if len(p) != 1 || slices.Contains(w, OfficeMissingFormulaResult) {
		t.Fatalf("pages = %q, warnings = %v", p, w)
	}
	for _, text := range []string{"1,460.00", "Correct", "1230", "Cached"} {
		if !strings.Contains(p[0], text) {
			t.Errorf("missing %s in %q", text, p)
		}
	}
	if strings.Contains(p[0], "Private") || strings.Contains(p[0], "STALE") {
		t.Errorf("unexpected private or stale value in %q", p)
	}
}

func TestODSFormulaMissingCacheAndCycle(t *testing.T) {
	p, w := odsPDFText(t, `<table:table table:name="A"><table:table-row>
		<table:table-cell table:formula="of:=[.B1]+1"/><table:table-cell table:formula="of:=[.A1]+1"/>
		<table:table-cell table:formula="of:=MISSING()"/>
	</table:table-row></table:table>`, "")
	if len(p) != 1 || !slices.Contains(w, OfficeMissingFormulaResult) || !strings.Contains(p[0], "MISSING") {
		t.Fatalf("pages=%q warnings=%v", p, w)
	}
}

func TestODSRepeatedTitlesAndManualBreaks(t *testing.T) {
	styles := `<style:style style:name="break" style:family="table-row"><style:table-row-properties fo:break-before="page"/></style:style>`
	p, _ := odsPDFText(t, `<table:table table:name="A">
	<table:table-header-rows><table:table-row><table:table-cell><text:p>HEADER</text:p></table:table-cell></table:table-row></table:table-header-rows>
	<table:table-row><table:table-cell><text:p>Before</text:p></table:table-cell></table:table-row>
	<table:table-row table:style-name="break"><table:table-cell><text:p>After</text:p></table:table-cell></table:table-row></table:table>`, styles)
	if len(p) != 2 || !strings.Contains(p[0], "HEADER") || !strings.Contains(p[1], "HEADER") || !strings.Contains(p[0], "Before") || !strings.Contains(p[1], "After") {
		t.Fatalf("unexpected pages: %q", p)
	}
}

func TestODSExpansionLimits(t *testing.T) {
	for _, test := range []struct {
		row, cell string
		want      error
	}{
		{`table:number-rows-repeated="10000"`, `table:number-columns-repeated="10000"`, ErrOfficeTooLarge},
		{`table:number-rows-repeated="1048577"`, "", ErrOfficeTooLarge},
		{"", `table:number-columns-repeated="16385"`, ErrOfficeTooLarge},
		{"", `table:number-columns-repeated="0"`, ErrInvalidOfficeDocument},
		{"", `table:number-columns-spanned="-2"`, ErrInvalidOfficeDocument},
		{"", `table:number-columns-spanned="500" table:number-rows-spanned="500"`, ErrOfficeTooLarge},
	} {
		body := `<table:table table:name="Sheet"><table:table-row ` + test.row + `><table:table-cell ` + test.cell + `><text:p>test</text:p></table:table-cell></table:table-row></table:table>`
		src := odfTestFile(t, "ods", body, "")
		var dst bytes.Buffer
		_, err := NewOfficeConverter(goregular.TTF, "").Convert(t.Context(), bytes.NewReader(src), int64(len(src)), &dst, "ods")
		if !errors.Is(err, test.want) {
			t.Errorf("%s %s: got %v, want %v", test.row, test.cell, err, test.want)
		}
	}
}

func TestODSDateAndTimeFormatting(t *testing.T) {
	styles := `<number:date-style style:name="date"><number:year number:style="long"/><number:text>-</number:text><number:month number:style="long"/><number:text>-</number:text><number:day number:style="long"/></number:date-style>
	<number:time-style style:name="clock"><number:hours number:style="long"/><number:text>:</number:text><number:minutes number:style="long"/></number:time-style>
	<style:style style:name="calendar" style:family="table-cell" style:data-style-name="date"/>
	<style:style style:name="time" style:family="table-cell" style:data-style-name="clock"/>`
	body := `<table:calculation-settings><table:null-date table:date-value="1904-01-01"/></table:calculation-settings>
	<table:table table:name="Time"><table:table-row>
	<table:table-cell table:style-name="calendar" office:value-type="date" office:date-value="2024-02-28"/>
	<table:table-cell table:style-name="calendar" table:formula="of:=[.A1]+1"/>
	<table:table-cell table:style-name="time" office:value-type="time" office:time-value="PT13H05M"/>
	<table:table-cell table:style-name="calendar" office:value-type="float" office:value="1"/>
	</table:table-row></table:table>`
	p, w := odsPDFText(t, body, styles)
	for _, v := range []string{"2024-02-28", "2024-02-29", "13:05", "1904-01-02"} {
		if len(p) != 1 || !strings.Contains(p[0], v) {
			t.Errorf("missing %q in %q, warnings=%v", v, p, w)
		}
	}
}

func TestODSConditionalFormatsAndRichText(t *testing.T) {
	styles := `<style:style style:name="em" style:family="text"><style:text-properties fo:font-weight="bold" fo:color="#aa3300"/></style:style>`
	body := `<table:table table:name="A" xmlns:calcext="urn:org:documentfoundation:names:experimental:calc:xmlns:calcext:1.0">
	<table:table-row>
		<table:table-cell office:value-type="float" office:value="4321"/>
		<table:table-cell office:value-type="float" office:value="6876"/>
		<table:table-cell><text:p>Plain <text:span text:style-name="em">Bold</text:span></text:p></table:table-cell>
	</table:table-row>
	<calcext:conditional-formats>
		<calcext:conditional-format calcext:target-range-address="A.A1:A.A1">
			<calcext:data-bar calcext:show-value="false" calcext:positive-color="#3366ff">
				<calcext:formatting-entry calcext:type="number" calcext:value="0"/>
				<calcext:formatting-entry calcext:type="formula" calcext:value="=Maximum"/>
			</calcext:data-bar>
		</calcext:conditional-format>
	</calcext:conditional-formats></table:table>
	<table:named-expressions><table:named-expression table:name="Maximum" table:expression="SUM([A.A1:.B1])"/></table:named-expressions>`
	p, _ := odsPDFText(t, body, styles)
	if len(p) != 1 || strings.Contains(p[0], "4321") || !strings.Contains(p[0], "6876") || !strings.Contains(p[0], "Bold") {
		t.Errorf("bad data bar or rich text %q", p)
	}
}

func TestODSOverflowContinuesOnAdjacentPage(t *testing.T) {
	styles := `<style:style style:name="wide" style:family="table-column"><style:table-column-properties style:column-width="450pt"/></style:style>
	<style:style style:name="thin" style:family="table-column"><style:table-column-properties style:column-width="32pt"/></style:style>`
	p, _ := odsPDFText(t, `<table:table table:name="Spill">
	<table:table-column table:style-name="wide"/><table:table-column table:style-name="thin"/>
	<table:table-row><table:table-cell/><table:table-cell><text:p>ABCDEFGH123456</text:p></table:table-cell></table:table-row>
	</table:table>`, styles)
	if len(p) != 2 || !strings.Contains(strings.Join(strings.Fields(strings.Join(p, "")), ""), "ABCDEFGH123456") {
		t.Errorf("unexpected spill text %q", p)
	}
}

// The XML row height of an optimal row is not a clipping rectangle.
// Go PDF text extraction also returns off-clip glyphs, so checking for the
// strings alone would miss the last line overlapping the following row.
func TestODSOptimalRowAccommodatesWrappedText(t *testing.T) {
	for _, tc := range []struct {
		name, height, optimal string
		min, max              float64
	}{
		{"optimal", "12pt", "true", 40, 65},
		{"fixed", "32pt", "false", 30, 36},
	} {
		t.Run(tc.name, func(t *testing.T) {
			styles := `<style:style style:name="row" style:family="table-row"><style:table-row-properties style:row-height="` + tc.height + `" style:use-optimal-row-height="` + tc.optimal + `"/></style:style>
			<style:style style:name="wrapped" style:family="table-cell"><style:table-cell-properties fo:wrap-option="wrap" style:vertical-align="top"/></style:style>`
			f, _ := odsTestPDF(t, `<table:table table:name="Main">
				<table:table-row table:style-name="row"><table:table-cell table:style-name="wrapped"><text:p>Alpha<text:line-break/>Beta<text:line-break/>Gamma</text:p></table:table-cell></table:table-row>
				<table:table-row><table:table-cell><text:p>Delta</text:p></table:table-cell></table:table-row>
			</table:table>`, styles)
			page, err := f.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			text, err := page.Text(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			y := map[string]float64{}
			for _, line := range text.Lines {
				for _, word := range line.Words {
					y[word.Text] = line.Y
				}
			}
			span := math.Abs(y["Delta"] - y["Alpha"])
			if len(y) != 4 || span < tc.min || span > tc.max || math.Abs(y["Gamma"]-y["Delta"]) < 8 {
				t.Fatalf("overlap or unexpected row height: %v", y)
			}
		})
	}
}

func TestODSColumnBreakRespectsPhysicalWidthOfMergedHeading(t *testing.T) {
	styles := `<style:style style:name="wide" style:family="table-column"><style:table-column-properties style:column-width="390pt"/></style:style>
	<style:style style:name="small" style:family="table-column"><style:table-column-properties style:column-width="75pt"/></style:style>`
	p, _ := odsPDFText(t, `<table:table table:name="Main">
	<table:table-column table:style-name="wide"/><table:table-column table:style-name="small" table:number-columns-repeated="2"/>
	<table:table-row><table:table-cell/><table:table-cell table:number-columns-spanned="2"><text:p>Heading</text:p></table:table-cell><table:covered-table-cell/></table:table-row>
	<table:table-row><table:table-cell/><table:table-cell><text:p>Before</text:p></table:table-cell><table:table-cell><text:p>After</text:p></table:table-cell></table:table-row>
	</table:table>`, styles)
	if len(p) != 2 || !strings.Contains(p[0], "Heading") || !strings.Contains(p[0], "Before") || strings.Contains(p[1], "Heading") || !strings.Contains(p[1], "After") {
		t.Fatalf("unexpected pages %q", p)
	}
}
