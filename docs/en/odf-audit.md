# OpenDocument print comparison

[简体中文](../odf-audit.md) · English

Native Go and the browser worker matched on all 38 files (91 pages) in the December 2026 run. Both used the minimal font build and the same Noto Sans SC fallback. LibreOffice 7.4.7.2 exported the same page counts. Compared with its PDFs, 22 files had the same normalized text sequence and 31 had the same character counts irrespective of order. The 72 DPI images differed on 91 pages.

The three `sample.od*` files are in [testdata/office](../../testdata/office/). To reproduce the remaining inputs, save the DOCX, XLSX and PPTX fixtures in that directory as ODT, ODS and ODP with LibreOffice, retaining their base names. Exclude the two-part synthetic `sample_zh.docx`, which this LibreOffice version could not load. Export the resulting OpenDocument files as PDF and name each reference `<filename including extension>.pdf`. Use the [reference comparison](conversion-regression.md) with `-tags minimal_fonts` and `-reference-dir`.

The character counts come from the Go PDF extractor. They measure differences in extracted text, including characters inside clips, symbols and encoding substitutions. A second pass with PyMuPDF found matching non-whitespace character counts in 31 files. LibreOffice duplicates some glyphs across adjacent pages in `NumberFormatTests.ods` and `stress020.ods`. In `stress009.odt`, the bullet characters differ. The last three columns below count affected pages.

Four other files differ in extracted character counts. The reference for `BubbleChart.ods` repeats the final `s` of the chart title on the next page. In `49273.ods` the converter includes one additional `d` at a merged cell boundary. In `RadarFilled.ods` the data values agree, with automatic ticks at intervals of 2 in the converter and 4 in the reference. For `bug64693.odp` the converter shows a readable Chinese object name where the reference has garbled characters.

The only size difference above 0.03 pt is page 10 of `WithChartSheet.ods`. The chart sheet specifies landscape without explicit paper dimensions. The converter follows that orientation and LibreOffice exported portrait. On the other 90 pages, the median per-page mean absolute grayscale difference was 0.96% of the full range. The largest was 9.05% on page 4 of `shapes.odp`. The comparison used PyMuPDF grayscale at 72 DPI and resized the reference with bilinear interpolation only if pixel dimensions differed. Backgrounds contribute to the average, so check text and graphics separately.

| File | Pages | Missing | Extra | Size | Text order | Pixels |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `54542_cropped_bitmap.odp` | 1 | 0 | 0 | 0 | 0 | 1 |
| `backgrounds.odp` | 4 | 0 | 0 | 0 | 1 | 4 |
| `bar-chart.odp` | 1 | 0 | 0 | 0 | 0 | 1 |
| `bug64693.odp` | 1 | 16 | 6 | 0 | 1 | 1 |
| `layouts.odp` | 10 | 0 | 0 | 0 | 0 | 10 |
| `pie-chart.odp` | 1 | 0 | 0 | 0 | 0 | 1 |
| `sample.odp` | 2 | 0 | 0 | 0 | 0 | 2 |
| `sample_pptx_grouping_issues.odp` | 1 | 0 | 0 | 0 | 0 | 1 |
| `SampleShow.odp` | 2 | 0 | 0 | 0 | 1 | 2 |
| `shapes.odp` | 6 | 0 | 0 | 0 | 2 | 6 |
| `smartart-simple.odp` | 1 | 0 | 0 | 0 | 1 | 1 |
| `table-with-theme.odp` | 1 | 0 | 0 | 0 | 0 | 1 |
| `WithMaster.odp` | 2 | 0 | 0 | 0 | 0 | 2 |
| `49156.ods` | 2 | 0 | 0 | 0 | 1 | 2 |
| `49273.ods` | 5 | 5 | 3 | 0 | 2 | 5 |
| `BubbleChart.ods` | 2 | 12 | 0 | 2 | 2 | 2 |
| `Log2Scatter.ods` | 1 | 0 | 0 | 0 | 0 | 1 |
| `NumberFormatTests.ods` | 9 | 592 | 0 | 1 | 5 | 9 |
| `PercentStackedArea.ods` | 1 | 0 | 0 | 0 | 1 | 1 |
| `picture-and-shape-same-size.ods` | 1 | 0 | 0 | 0 | 0 | 1 |
| `RadarFilled.ods` | 1 | 0 | 4 | 0 | 1 | 1 |
| `sample.ods` | 1 | 0 | 0 | 1 | 0 | 1 |
| `SampleSS.ods` | 2 | 0 | 0 | 2 | 0 | 2 |
| `ShrinkToFit.ods` | 1 | 0 | 0 | 0 | 0 | 1 |
| `simple-monthly-budget.ods` | 2 | 0 | 0 | 0 | 1 | 2 |
| `stress020.ods` | 6 | 19 | 0 | 0 | 3 | 6 |
| `WithChartSheet.ods` | 10 | 0 | 0 | 10 | 1 | 10 |
| `WithVariousData.ods` | 1 | 0 | 0 | 1 | 0 | 1 |
| `ComplexNumberedLists.odt` | 1 | 0 | 0 | 0 | 0 | 1 |
| `headerFooter.odt` | 1 | 0 | 0 | 0 | 0 | 1 |
| `NumberingWOverrides.odt` | 1 | 0 | 0 | 0 | 0 | 1 |
| `sample.odt` | 1 | 0 | 0 | 0 | 0 | 1 |
| `SampleDoc.odt` | 2 | 0 | 0 | 0 | 0 | 2 |
| `SimpleHeadThreeColFoot.odt` | 2 | 0 | 0 | 0 | 1 | 2 |
| `stress009.odt` | 2 | 240 | 14 | 0 | 2 | 2 |
| `table_footnotes.odt` | 1 | 0 | 0 | 0 | 0 | 1 |
| `TestTableCellAlign.odt` | 1 | 0 | 0 | 0 | 0 | 1 |
| `VariousPictures.odt` | 1 | 0 | 0 | 0 | 0 | 1 |
