# Format compatibility and known limitations

[简体中文](../format-compatibility.md) · English

Native Go and browser WASM share the conversion implementation. Regression tests check the generated PDFs and representative text. Layout review against the original application or an independent reference PDF also checks pagination, fonts, graphics, and text extraction. See [Conversion regression and reference PDFs](conversion-regression.md) for reproduction steps.

## By format

| Format | Current limits and cases needing review |
| --- | --- |
| DOCX | Representative fixtures pass conversion and text checks. Font metrics, pagination, and drawing layout still need document-by-document comparison with independent references. |
| DOC (Word 6, 95, 97 and later) | Font substitution can change wrapping and paragraph spacing. Mixed encodings, Word 6/95 lists, notes containing tables or images, floating content in columns, and linked or overflowing text boxes need more fixtures. |
| Flat DOC (Word 1.x/2.0 for Windows) | Body text, basic sections, text headers and footers, and pagination are covered. Original font appearance, character colors, complex borders, tables, pictures, and notes need further work. Word 1.x and fast-save text ordering are covered mainly by synthetic records. |
| XLS / XLSX | Print areas, repeating row and column titles, and merged cells or drawings that cross page boundaries need combined coverage. Printed comments, chart-sheet headers and footers, some controls, 3D charts, and dual-axis charts have coverage gaps. Early BIFF2–4 layouts still need comparison with the original applications' print output. |
| PPT / PPTX | Master inheritance, text in embedded metafiles, and complex drawing effects have coverage gaps. PPT 2.0–4.0 especially needs review of group effects, OLE previews, some QuickDraw operations, and substitute-font spacing. PowerPoint 2.0 and 3.0 have been tested with external files, and the repository still needs redistributable real-world fixtures. |
| OFD | Documents without embedded fonts may use substitutes. The page can retain the appearance of embedded glyphs without Unicode mappings. Text search covers the mapped characters. |
| PDF repair | Adobe-GB1 font replacement covers a subset of encodings and glyphs. This repair path returns an error for missing substitute glyphs, uncovered encodings, forms, optional content layers, or annotation appearances that require inspection. WinAnsi replacement has gaps for symbolic fonts and unrecognized glyphs. |

Use the Office `layout_changed` warning to identify files for layout review. Spreadsheets may also report `missing_formula_result`, some presentations may report `external_images`, and unavailable glyphs can produce `missing_glyphs`.

## Fixtures to revisit

| Fixture | Observed result and remaining checks |
| --- | --- |
| [`SampleDoc.docx`](../../testdata/office/SampleDoc.docx) | Both pages preserve the text. With the same Arial Black font, the baseline interval across the three lines on page 2 is about 35.95 pt, up from 32.08 pt. The LibreOffice 26.8.3.1 reference is about 35.90 pt. |
| [`SimpleHeadThreeColFoot.docx`](../../testdata/office/SimpleHeadThreeColFoot.docx) | Applying the default paragraph style, line spacing, and spacing after empty paragraphs reduces the baseline difference for the last body line on page 1 from about 67 pt to about 2 pt. Header and footer alignment still differs. |
| [`Word6_sections2.doc`](../../testdata/legacy/Word6_sections2.doc) | The previous release and candidate both produce two pages, and the heading rules are restored. Page 1 still differs in wrapping, paragraph spacing, and indentation. The footer path also differs and should be recorded separately when comparing body text. |
| [`newsslid.doc`](../../testdata/legacy/newsslid.doc) | Go and WASM produce 13 pages, matching the saved pagination and page headings. LibreOffice 26.8.3.1 produces 17 pages with different subtitle wrapping and footers. Print output from the original Word version remains to be compared. |
| [`SimpleScatterChart.xls`](../../testdata/legacy/SimpleScatterChart.xls) | Go and WASM produce two pages, one for the embedded chart and one for the chart sheet. LibreOffice 26.8.3.1 produced three pages with its base fonts and two after installing Carlito and Caladea. Series markers are fixed. Review the right edge, frame, and legend position. |
| [`SampleSS.xlsx`](../../testdata/office/SampleSS.xlsx) | Page 2 retains the yellow cell background and bold blue text. Page count and normalized text match across Go, WASM, and the LibreOffice 26.8.3.1 reference PDF. |
| [`WithChartSheet.xlsx`](../../testdata/office/WithChartSheet.xlsx) | The output still has nine pages. Page 1 shows `Electronics` in full. The `2007` heading and its two columns stay together, and the chart sheet uses the saved absolute anchor. Pivot table cells retain their cached values and cell formats. Page 9 shows all eight category labels in full. Longer labels wrap below the plot. |
| [`SampleShow.ppt`](../../testdata/legacy/SampleShow.ppt) / [`SampleShow.pptx`](../../testdata/office/SampleShow.pptx) | The legacy PPT placeholder borders and green italics are fixed, and text around curly apostrophes is searchable in both formats. PPTX titles inherit vertical centering and the subtitle inherits its gray theme color. Bullets and list text share a baseline on page 2. Small bullet weights and text extraction order on page 2 still differ for legacy PPT. |
| [`pictures.ppt`](../../testdata/legacy/pictures.ppt) | Native Go and WASM match on all five pages. LibreOffice 25.2.3.2 could not open the file, so an independent reference PDF is still needed. |
| Macintosh PowerPoint 2.0 `Columbus` / `Leesme eerst` | Page counts match the LibreOffice 26.8.3.1 references at 11 and one. The references have larger page boxes, and text order and rendered pixels differ. The Go output for `Columbus` has eight fewer visible characters. |
| [`hello.ofd`](../../testdata/office/hello.ofd) | The width-matched Kai subset resolved the overlapping title glyphs. Go, WASM, and the reference PDF each have one page and 19 non-whitespace characters. |
| `GBT_38540-2020.ofd` | All outputs have 12 pages. Go and WASM preserve all 4,045 mappable non-whitespace source characters on their respective pages and render another 5,144 private-use glyph references as outlines. The reference PDF's count of 9,169 includes custom font encoding values. Use MuPDF to check glyphs and layout on pages 3 and 11. |

The table draws on prior release verification. [CUPS Web historical record](https://github.com/hanxi/cups-web/blob/516e387cc1ce5b500b869c75418ddfd33d22598f/docs/en/docker-build.md) · [OFD source file](https://github.com/zc310/ofd-fixtures/blob/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata/pdf2ofd/GBT_38540-2020.ofd) · [OFD reference PDF](https://github.com/zc310/ofd-fixtures/blob/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata/standards/GBT_38540-2020.pdf)
