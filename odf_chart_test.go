package docconvert

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"

	"github.com/hanxi/docconvert/internal/odf"
	"github.com/hanxi/docconvert/internal/sheetplot"
)

func TestODFChartStylesRangesAndLinkedPlaceholder(t *testing.T) {
	const styles = `<number:currency-style style:name="money"><number:currency-symbol>$</number:currency-symbol><number:number number:grouping="true" number:decimal-places="2"/></number:currency-style>
 <style:style style:name="amount" style:family="chart" style:data-style-name="money"/>
 <style:style style:family="chart" style:name="caption"><style:text-properties fo:font-size="18pt" fo:font-weight="bold"/></style:style>
 <style:style style:family="chart" style:name="p"><style:graphic-properties draw:fill-color="#cc0000"/></style:style>`
	const body = `<chart:chart chart:class="chart:circle"><chart:title chart:style-name="caption"><text:p>Revenue</text:p></chart:title><chart:legend chart:legend-position="end"/>
 <chart:plot-area><chart:axis chart:dimension="x"><chart:categories table:cell-range-address="local.$B$1:.$C$1"/></chart:axis>
 <chart:series chart:style-name="amount" chart:values-cell-range-address="local.$B$2:.$C$2" chart:label-cell-address="local.$A$2">
 <chart:data-point chart:style-name="p" chart:repeated="2"/></chart:series></chart:plot-area>
 <table:table table:name="local"><table:table-row><table:table-cell/><table:table-cell><text:p>One</text:p></table:table-cell><table:table-cell><text:p>Two</text:p></table:table-cell></table:table-row>
 <table:table-row><table:table-cell><text:p>Sales</text:p></table:table-cell><table:table-cell office:value="2.5"/><table:table-cell office:value="10"/></table:table-row>
 </table:table></chart:chart>`
	// Exercise the same object lookup as a LibreOffice chart with a preview
	// placeholder. A placeholder must not shadow the item's linked content.
	data := odfTestFile(t, "odp", `<draw:page><draw:frame svg:width="300pt" svg:height="200pt"><draw:object xlink:href="./Chart%201"><text:p/></draw:object></draw:frame></draw:page>`, "")
	parts := func(data []byte) map[string]string {
		t.Helper()
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		entries := map[string]string{}
		for _, f := range z.File {
			stream, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(stream)
			stream.Close()
			if err != nil {
				t.Fatal(err)
			}
			entries[f.Name] = string(b)
		}
		return entries
	}
	items := parts(data)
	contents := parts(odfTestFile(t, "odp", body, styles))["content.xml"]
	items["Chart 1/content.xml"] = strings.ReplaceAll(contents, "office:presentation", "office:chart")
	out, _ := convertODPTest(t, officeTestArchive(t, items), ODFOptions{})
	text := odpPageText(t, out)[0]
	if !strings.Contains(text, "Revenue") || !strings.Contains(text, "One") || !strings.Contains(text, "Two") {
		t.Fatalf("printed chart %q", text)
	}
	doc, err := odf.Open(t.Context(), "odp", func(name string, limit int64) ([]byte, error) {
		content, ok := items[name]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return []byte(content), nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	root, err := doc.Object(doc.Body.All("draw:object")[0])
	if err != nil {
		t.Fatal(err)
	}
	chart, err := odfChart(root)
	if err != nil {
		t.Fatal(err)
	}
	if chart.Kind != sheetplot.PieChart || chart.HolePercent != 0 || !chart.TitleFont.Bold || chart.TitleFont.Size != 18 || chart.LegendDock != "r" || len(chart.Series) != 1 {
		t.Fatalf("%+v", chart)
	}
	ser := chart.Series[0]
	if got := chartNumber(2400.5, ser.ValueFormat); got != "$2,400.50" {
		t.Fatalf("currency label = %q, pattern %q", got, ser.ValueFormat)
	}
	if ser.Name != "Sales" || len(ser.Values) != 2 || ser.Values[0].Number != 2.5 || ser.Values[1].Number != 10 || ser.PointColors[1] != [3]uint8{204, 0, 0} {
		t.Fatalf("%+v", ser)
	}
	root.All("chart:data-point")[0].Attr["chart:repeated"] = "999999999"
	if _, err = odfChart(root); !errors.Is(err, ErrOfficeTooLarge) {
		t.Fatalf("repeated points %v", err)
	}
}

func readODFChartTest(t *testing.T, content, styles string) sheetplot.Chart {
	t.Helper()
	source := odfTestFile(t, "ods", content, styles)
	files, err := checkedArchive(bytes.NewReader(source), int64(len(source)))
	if err != nil {
		t.Fatal(err)
	}
	d, err := openODF(t.Context(), files, "ods", nil)
	if err != nil {
		t.Fatal(err)
	}
	chart, err := odfChart(d.Content)
	if err != nil {
		t.Fatal(err)
	}
	return chart
}

func TestODFChartCachedCategoryLevels(t *testing.T) {
	const styles = `<style:style style:name="axis" style:family="chart">
 <style:chart-properties chart:gap-width="135"/><style:text-properties fo:font-size="9pt"/>
 </style:style>
 <style:style style:name="legend" style:family="chart"><style:text-properties fo:font-size="11pt"/></style:style>`
	const body = `<chart:chart chart:class="chart:bar">
 <chart:legend chart:style-name="legend" chart:legend-position="end"/>
 <chart:plot-area><chart:axis chart:dimension="y" chart:style-name="axis"/>
 <chart:axis chart:dimension="x"><chart:categories table:cell-range-address="Sales.A2:Sales.B4"/></chart:axis>
 <chart:series chart:values-cell-range-address="Sales.AB2:Sales.AB4" chart:label-cell-address="Sales.AB1"/></chart:plot-area>
 <table:table table:name="local-table">
 <table:table-header-rows><table:table-row><table:table-cell/><table:table-cell><text:p/></table:table-cell></table:table-row></table:table-header-rows>
 <table:table-rows>
 <table:table-row><table:table-cell office:value="2030"><text:p>2030 Budget</text:p>
 <text:list><text:list-item><text:p>2030</text:p></text:list-item><text:list-item><text:p>Budget</text:p></text:list-item></text:list></table:table-cell>
 <table:table-cell office:value="20"/></table:table-row>
 <table:table-row><table:table-cell><text:p>2030 Actual</text:p>
 <text:list><text:list-item><text:p/></text:list-item><text:list-item><text:p>Actual</text:p></text:list-item></text:list></table:table-cell>
 <table:table-cell office:value="15"/></table:table-row>
 <table:table-row><table:table-cell><text:p>Overall</text:p>
 <text:list><text:list-item><text:p>Overall</text:p></text:list-item><text:list-item><text:p/></text:list-item></text:list></table:table-cell>
 <table:table-cell office:value="35"/></table:table-row>
 </table:table-rows></table:table></chart:chart>`
	chart := readODFChartTest(t, body, styles)
	if chart.BarGap == nil || *chart.BarGap != 135 || chart.LabelSize != 9 {
		t.Fatalf("chart axis settings %+v", chart)
	}
	series := chart.Series[0]
	if series.Name != "Column AB" || series.Categories[0] != "2030 Budget" || len(series.CategoryLevels) != 3 {
		t.Fatalf("chart labels %+v", series)
	}
	for i, want := range []string{"2030/Budget", "2030/Actual", "Overall/"} {
		if got := strings.Join(series.CategoryLevels[i], "/"); got != want {
			t.Errorf("category %d = %q, want %q", i, got, want)
		}
	}
}

func TestODFChartPolarDirection(t *testing.T) {
	const body = `<chart:chart chart:class="chart:filled-radar">
 <chart:plot-area><chart:axis chart:dimension="x" chart:style-name="labels"/><chart:axis chart:dimension="y" chart:style-name="values"/>
 <chart:series chart:class="chart:filled-radar"/></chart:plot-area>
 <table:table><table:table-row><table:table-cell/><table:table-cell><text:p>Traffic</text:p></table:table-cell></table:table-row>
 <table:table-row table:number-rows-repeated="4"><table:table-cell/><table:table-cell office:value="9"/></table:table-row></table:table>
 </chart:chart>`
	for _, pair := range []struct {
		reverse string
		want    bool
	}{{"true", false}, {"false", true}} {
		styles := `<style:style style:name="labels" style:family="chart">
   <style:chart-properties chart:reverse-direction="` + pair.reverse + `" chart:display-label="false"/></style:style>
   <style:style style:name="values" style:family="chart"><style:chart-properties chart:reverse-direction="true"/></style:style>`
		chart := readODFChartTest(t, body, styles)
		if !chart.FillRadar || !chart.HideRadarLabels || chart.XAxis.Reverse != pair.want || !chart.YAxis.Reverse {
			t.Errorf("polar chart reversal %s: %+v", pair.reverse, chart)
		}
		cartesian := readODFChartTest(t, strings.ReplaceAll(body, "filled-radar", "line"), styles)
		if cartesian.XAxis.Reverse == pair.want || cartesian.HideRadarLabels {
			t.Errorf("cartesian chart reversal %s: %+v", pair.reverse, cartesian)
		}
	}
}

func TestODFChartBubbleDomainOrder(t *testing.T) {
	const body = `<chart:chart chart:class="chart:bubble"><chart:plot-area>
 <chart:series chart:values-cell-range-address="local.B2:local.B3" chart:label-cell-address="local.B1">
 <chart:domain table:cell-range-address="local.C2:local.C3"/><chart:domain table:cell-range-address="local.D2:local.D3"/>
 </chart:series></chart:plot-area>
 <table:table table:name="local">
 <table:table-row><table:table-cell/><table:table-cell><text:p>Mass</text:p></table:table-cell></table:table-row>
 <table:table-row><table:table-cell/><table:table-cell office:value="12"/><table:table-cell office:value="5"/><table:table-cell office:value="8"/></table:table-row>
 <table:table-row><table:table-cell/><table:table-cell office:value="-4"/><table:table-cell office:value="2"/><table:table-cell office:value="9"/></table:table-row>
 </table:table></chart:chart>`
	chart := readODFChartTest(t, body, "")
	series := chart.Series[0]
	if chart.Bubbles.ShowNegative || series.Name != "Mass" || series.X[0].Number != 8 || series.Values[0].Number != 5 || series.BubbleSizes[0].Number != 12 || series.BubbleSizes[1].Number != -4 {
		t.Fatalf("bubble coordinates %+v", series)
	}
}
