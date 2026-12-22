# Office print PDFs by fixture

[简体中文](../office-audit.md) · English

The December 2026 local run covered 82 files and 422 pages. Every page had visible content. Text could be extracted from 404 pages. The other 18 contained only graphics or pictures. Each of the six formats has Chinese examples. The check ended at the PDF received by a local mock IPP printer. No physical printer or Microsoft Office installation was used.

| Corpus | Files | Printed pages | Same page count as version 7 | Same as version 26 | Neither opened the source |
| --- | ---: | ---: | ---: | ---: | ---: |
| Original DOC, XLS and PPT | 43 | 337 | 40 | 39 | 2 |
| Additional Chinese DOC, XLS and PPT | 3 | 3 | 3 | 3 | 0 |
| DOCX, XLSX and PPTX | 36 | 82 | 33 | 31 | 1 |
| Total | 82 | 422 | 76 | 73 | 3 |

| Format | Files | Pages | Pages with extractable text |
| --- | ---: | ---: | ---: |
| DOC | 13 | 38 | 38 |
| XLS | 18 | 45 | 43 |
| PPT | 15 | 257 | 245 |
| DOCX | 10 | 13 | 13 |
| XLSX | 14 | 38 | 38 |
| PPTX | 12 | 31 | 27 |

## Method

- A Linux build used Noto Sans SC and the bundled fonts. Native and browser conversions used the same code and assets. The CUPS Web target `make test-docconvert-parity` compares page dimensions, extracted text and 72 DPI renders. The `make test-office-print` target compares each API page with the rendered PDF submitted over IPP by scheduled printing.
- A separate headless Chromium 143.0.7499.0 run used the frontend conversion function with the production worker, WASM and compressed font assets. Each of the 82 files ran twice, once with a static test server and once with the Go server serving its embedded assets. All 422 pages matched native output in dimensions, extracted text and 72 DPI color renders using PyMuPDF. Two additional mixed-format jobs spanning all six formats produced 13 matching A4 sheets in the native and worker paths.
- 73 files returned `layout_changed` and nine produced no warnings. This warning flags a conversion step that could affect layout. It is independent of the reference page counts in the table. Tests explicitly list the 18 graphics-only pages and require extractable text on each of the remaining 404.
- Five files need the bundled bold CJK face. Tests check selected text on six pages for the embedded bold face and a single searchable copy. With the optional font deliberately unavailable in Chromium, `sample_zh.docx` kept all 355 non-whitespace characters on one page and returned a layout warning.
- Independent exports used LibreOffice 7.3.2 and 26.8.3.1 with Liberation, Carlito, Caladea and Noto Sans SC available. PyMuPDF 1.28.2 rendered each page in grayscale at 72 DPI for content, edge, paper size, image and text checks. A clipped chart may contain invisible text in the PDF. Inspect the rendered portions on both pages.
- Page counts follow **Go / version 7 / version 26**. Character counts follow **Go / version 7** and exclude whitespace. Excess counts follow **version 7 / Go** and sum the extra occurrences of each Unicode character, ignoring order. File paths and date fields vary with the environment. A dash indicates no direct reference. Matching counts can still hide differences in glyphs, positions, colors and drawings.

## Exceptions and additional checks

Both versions opened 79 originals. The three outputs agreed on page count for 72. The seven remaining cases are listed below.

- `newsslid.doc` has 13 saved pages. Each heading was checked against the saved pagination. Go keeps the condensed face and page breaks. Both references reflow to 17 pages.
- `testEXCEL_3.xls` Page 2 keeps United States above the Fresh and Processed columns. The text matches version 7 page by page. Version 26 fits the table on one page. All three PDFs contain 863 non-whitespace characters.
- `stress009.docx` records two pages in the document properties. Go and version 7 produce two pages and retain the header image. The last saved page break precedes the line “无限次数的数据读取操作”, which falls on the first page in Go and version 7. In version 26, only header and footer text is extractable on the third page.
- `49273.xlsx` and `stress020.xlsx` cover Chinese column widths, merged cells and headings across pages. The references paginate differently. Checks included Chinese dates, amounts, all twelve month headings and complete glyphs at merged heading breaks.
- `NumberFormatTests.xlsx` contains 10 and 1,304 non-empty saved values on two worksheets. A row-by-row check found all of them. Version 7 adds a page. Version 26 agrees with Go. Setting the unspecified paper to A4 in a copy still gave nine and eight pages respectively. The check does not evaluate formulas.
- In `simple-monthly-budget.xlsx` the data entry tip has `fPrintsWithSheet="0"`. Go omits the tip and prints the budget, chart and data bar. Both references put the tip on page 2. Removing only that object from a copy gave one page in version 7 and no text on page 2 in version 26.

Three originals could not be exported directly. For `backgrounds.ppt` and `pictures.ppt`, Apache POI HSLF 5.4.1 provided independent slide, fill and picture position records. Extracted vector pictures were inspected separately. The POI preview used different background tiling and gradients and left the PICT and EMF slides 4 and 5 of `pictures.ppt` blank, so only the object records were used for comparison. A temporary copy of `sample_zh.docx` added package content types and relationships, leaving the document and numbering XML intact. Version 26 produced one page with all 355 non-whitespace characters in the same order as Go. The three files still lack direct reference PDFs.

`Log2Scatter.xlsx`, `PercentStackedArea.xlsx` and `RadarFilled.xlsx` omit the paper size. Go defaults to A4 and both references chose Letter. Specifying A4 in separate copies produced matching paper sizes.

[Regression steps](conversion-regression.md) · [Legacy sources and licenses](../../testdata/legacy/SOURCES.md) · [Modern sources and licenses](../../testdata/office/SOURCES.md)

## Original legacy fixtures

| File | Pages | Characters | Excess | Check or difference |
| --- | ---: | ---: | ---: | --- |
| [`FloatingPictures.doc`](../../testdata/legacy/FloatingPictures.doc) | 8 / 8 / 8 | 8393 / 8346 | 41 / 88 | Shadow, outline, emboss and imprint text searchable once each on p. 2. Half-point character border on p. 3, three inline images on p. 4, table on pp. 6–7 and all 12 months in the print drawing on p. 7. Rotation, colors, dates and symbols differ |
| [`footnote.doc`](../../testdata/legacy/footnote.doc) | 1 / 1 / 1 | 35 / 35 | 0 / 0 | Footnote mark and text |
| [`Lists.doc`](../../testdata/legacy/Lists.doc) | 2 / 2 / 2 | 483 / 483 | 16 / 16 | OL 2.2.3 stays on p. 1. Reference bullets use private-use codes |
| [`newsslid.doc`](../../testdata/legacy/newsslid.doc) | 13 / 17 / 17 | 2738 / 2759 | 133 / 112 | All 13 page headings match saved pagination. Both references reflow to 17 pages |
| [`PngPicture.doc`](../../testdata/legacy/PngPicture.doc) | 1 / 1 / 1 | 35 / 35 | 0 / 0 | PNG and body text |
| [`SampleDoc.doc`](../../testdata/legacy/SampleDoc.doc) | 2 / 2 / 2 | 105 / 105 | 0 / 0 | Two pages of text and the page break |
| [`simple-table.doc`](../../testdata/legacy/simple-table.doc) | 1 / 1 / 1 | 189 / 189 | 0 / 0 | Cell text and borders |
| [`table-merges.doc`](../../testdata/legacy/table-merges.doc) | 1 / 1 / 1 | 11 / 11 | 0 / 0 | Merged cells and row boundaries |
| [`word2.doc`](../../testdata/legacy/word2.doc) | 4 / 4 / 4 | 5390 / 5386 | 0 / 4 | Table and footer. Four trailing Y characters from the source are absent in reference extraction |
| [`Word6.doc`](../../testdata/legacy/Word6.doc) | 1 / 1 / 1 | 35 / 35 | 0 / 0 | Word 6 text and font |
| [`Word6_sections2.doc`](../../testdata/legacy/Word6_sections2.doc) | 2 / 2 / 2 | 3178 / 3224 | 84 / 38 | All 56 body lines wrap identically. References refresh the footer path |
| [`Word95.doc`](../../testdata/legacy/Word95.doc) | 1 / 1 / 1 | 113 / 113 | 0 / 0 | Paragraphs and point sizes |
| [`backgrounds.ppt`](../../testdata/legacy/backgrounds.ppt) | 4 / — / — | 0 / — | — | Image, pattern, texture and gradient backgrounds checked against POI records |
| [`basic_test_ppt_file.ppt`](../../testdata/legacy/basic_test_ppt_file.ppt) | 2 / 2 / 2 | 133 / 133 | 0 / 0 | Titles and body on both slides |
| [`bug55902-mixedFontChineseCharacters.ppt`](../../testdata/legacy/bug55902-mixedFontChineseCharacters.ppt) | 1 / 1 / 1 | 41 / 41 | 0 / 0 | Chinese and Latin glyphs in mixed fonts |
| [`bullets.ppt`](../../testdata/legacy/bullets.ppt) | 2 / 2 / 2 | 221 / 221 | 0 / 0 | Lists and bullets on both slides |
| [`ecdl-paris.ppt`](../../testdata/legacy/ecdl-paris.ppt) | 16 / 16 / 16 | 3943 / 3878 | 107 / 172 | Master, live dates, numbering and bullets. Date formats differ |
| [`ecdl-paris2001.ppt`](../../testdata/legacy/ecdl-paris2001.ppt) | 16 / 16 / 16 | 3943 / 3895 | 65 / 113 | Master footer, dates and symbols. Checked number and footer separation |
| [`pictures.ppt`](../../testdata/legacy/pictures.ppt) | 5 / — / — | 0 / — | — | First two pictures measure 192 × 176 and 130 × 92 pt. Each of the last three vector pictures has a 200 × 200 pt frame |
| [`PowerPoint4.pp40.ppt`](../../testdata/legacy/PowerPoint4.pp40.ppt) | 87 / 87 / 87 | 9040 / 9796 | 756 / 0 | Question and answer frames. Reference extraction repeats 86 headings |
| [`PPT95.ppt`](../../testdata/legacy/PPT95.ppt) | 42 / 42 / 42 | 7927 / 7927 | 123 / 123 | Palette, bold, italics and bullets. Reference uses control codes. Slides 27 and 41 contain graphics only |
| [`SampleShow.ppt`](../../testdata/legacy/SampleShow.ppt) | 2 / 2 / 2 | 181 / 181 | 0 / 0 | Titles, subtitle, curly quotes and green italics. Carlito replaces Calibri. Bullet weight differs |
| [`table_test.ppt`](../../testdata/legacy/table_test.ppt) | 1 / 1 / 1 | 0 / 0 | 0 / 0 | Visible table lines with no extractable text |
| [`unc-oxford.ppt`](../../testdata/legacy/unc-oxford.ppt) | 38 / 38 / 38 | 11428 / 10855 | 212 / 785 | Separate title and subtitle. Footer, date format and symbols differ |
| [`unc-oxford2001.ppt`](../../testdata/legacy/unc-oxford2001.ppt) | 38 / 38 / 38 | 11428 / 11289 | 140 / 279 | Master text, numbering and bullets. Footer extraction differs |
| [`WithMaster.ppt`](../../testdata/legacy/WithMaster.ppt) | 2 / 2 / 2 | 132 / 132 | 0 / 0 | Master text, Calibri substitution and bold italics on both pages |
| [`44010-TwoCharts.xls`](../../testdata/legacy/44010-TwoCharts.xls) | 3 / 3 / 3 | 462 / 462 | 0 / 0 | Green shading, borders and bold text on p. 1. Tick precision, legends and axis titles on the two chart pages |
| [`BubbleChart.xls`](../../testdata/legacy/BubbleChart.xls) | 2 / 2 / 2 | 62 / 63 | 1 / 0 | Positive bubble sizes, hidden negatives, no major gridlines and full tick 10 on p. 2. Reference has one extra zero |
| [`LogScatter.xls`](../../testdata/legacy/LogScatter.xls) | 1 / 1 / 1 | 78 / 78 | 0 / 0 | Log ticks, horizontal major gridlines, four diamond markers, three 2.25 pt segments and right-hand legend |
| [`PercentStackedArea.xls`](../../testdata/legacy/PercentStackedArea.xls) | 1 / 1 / 1 | 134 / 134 | 0 / 0 | Percent axis and stacked areas. Right-hand legend follows the bands from top to bottom |
| [`RadarFilled.xls`](../../testdata/legacy/RadarFilled.xls) | 1 / 1 / 1 | 131 / 131 | 0 / 0 | Solid blue over red, right-hand legend starting with Baseline and outer tick preserved |
| [`reviews.xls`](../../testdata/legacy/reviews.xls) | 12 / 12 / 12 | 18205 / 18037 | 591 / 759 | Narrow-column clipping, dates and page furniture differ. Checked rendered cell boundaries |
| [`SampleSS.xls`](../../testdata/legacy/SampleSS.xls) | 2 / 2 / 2 | 131 / 131 | 0 / 0 | Two worksheets, bold blue text on yellow on p. 2 |
| [`SimpleChart.xls`](../../testdata/legacy/SimpleChart.xls) | 2 / 2 / 2 | 286 / 286 | 67 / 67 | All 15 dates and second-page legend. Saved date format and default series name differ from the reference |
| [`SimpleScatterChart.xls`](../../testdata/legacy/SimpleScatterChart.xls) | 2 / 2 / 2 | 94 / 94 | 0 / 0 | Both charts have 7 vertical and 9 horizontal grid positions. Turquoise 5 pt markers at zero are complete, with no connecting lines. The bottom legend and rightmost tick are visible |
| [`SimpleWithImages.xls`](../../testdata/legacy/SimpleWithImages.xls) | 2 / 2 / 2 | 0 / 0 | 0 / 0 | Images on both pages with no extractable text |
| [`SimpleWithPrintArea.xls`](../../testdata/legacy/SimpleWithPrintArea.xls) | 1 / 1 / 1 | 16 / 16 | 0 / 0 | Only the saved print area prints |
| [`StackedLine.xls`](../../testdata/legacy/StackedLine.xls) | 1 / 1 / 1 | 121 / 121 | 0 / 0 | Stacked lines, saved stroke widths, right-hand legend and category axis |
| [`testArraysAndTables.xls`](../../testdata/legacy/testArraysAndTables.xls) | 1 / 1 / 1 | 403 / 403 | 0 / 0 | Saved array formula results and tables |
| [`testEXCEL_3.xls`](../../testdata/legacy/testEXCEL_3.xls) | 2 / 2 / 1 | 863 / 863 | 0 / 0 | United States heading and both data columns stay together on p. 2. Both pages match version 7 text |
| [`testEXCEL_4.xls`](../../testdata/legacy/testEXCEL_4.xls) | 9 / 9 / 9 | 9956 / 9957 | 1 / 0 | Bold text and borders. The “employment r” on p. 4 continues as “eturns.” on p. 9. Version 7 extracts one extra e |
| [`testEXCEL_5.xls`](../../testdata/legacy/testEXCEL_5.xls) | 1 / 1 / 1 | 248 / 248 | 0 / 0 | Bold underlined title and three column headings, dollar signs and parentheses |
| [`testEXCEL_95.xls`](../../testdata/legacy/testEXCEL_95.xls) | 1 / 1 / 1 | 248 / 248 | 0 / 0 | Early BIFF currency formats and four bold underlined headings |

## Additional Chinese legacy fixtures

| File | Pages | Characters | Excess | Check or difference |
| --- | ---: | ---: | ---: | --- |
| [`TestChineseProperties.doc`](../../testdata/legacy/TestChineseProperties.doc) | 1 / 1 / 1 | 192 / 192 | 0 / 0 | One searchable copy of 世界雅虎 in an embedded bold face |
| [`bug55030.ppt`](../../testdata/legacy/bug55030.ppt) | 1 / 1 / 1 | 9 / 9 | 0 / 0 | Chinese title in an embedded bold face |
| [`chinese-provinces.xls`](../../testdata/legacy/chinese-provinces.xls) | 1 / 1 / 1 | 51 / 50 | 0 / 1 | Three Chinese place names are intact. Clipping of Latin text differs by one character |

## Modern Office

| File | Pages | Characters | Excess | Check or difference |
| --- | ---: | ---: | ---: | --- |
| [`ComplexNumberedLists.docx`](../../testdata/office/ComplexNumberedLists.docx) | 1 / 1 / 1 | 223 / 223 | 0 / 0 | Multilevel numbering and list order |
| [`headerFooter.docx`](../../testdata/office/headerFooter.docx) | 1 / 1 / 1 | 44 / 44 | 0 / 0 | Body, header and footer |
| [`NumberingWOverrides.docx`](../../testdata/office/NumberingWOverrides.docx) | 1 / 1 / 1 | 36 / 36 | 0 / 0 | Numbering overrides, continuation and restart. Character frequencies match |
| [`sample_zh.docx`](../../testdata/office/sample_zh.docx) | 1 / — / — | 355 / — | — | Bold Chinese title, mixed scripts and line spacing. The table headers start 150 pt apart, matching the source grid of 3000 twips. Text matches the supplemental reference after restoring package metadata |
| [`SampleDoc.docx`](../../testdata/office/SampleDoc.docx) | 2 / 2 / 2 | 105 / 105 | 0 / 0 | Body text across both pages |
| [`SimpleHeadThreeColFoot.docx`](../../testdata/office/SimpleHeadThreeColFoot.docx) | 2 / 2 / 2 | 295 / 295 | 0 / 0 | Middle footer centered at 306 pt. Last body line on p. 1 within about 1 pt of references |
| [`stress009.docx`](../../testdata/office/stress009.docx) | 2 / 2 / 3 | 1685 / 1685 | 15 / 15 | Bold Chinese text, automatic paragraph and list spacing, two light gray heading backgrounds per page and page numbers 1 and 2. Version 7 repeats page number 1 |
| [`table_footnotes.docx`](../../testdata/office/table_footnotes.docx) | 1 / 1 / 1 | 23 / 23 | 0 / 0 | Table footnote marker and text on one line |
| [`TestTableCellAlign.docx`](../../testdata/office/TestTableCellAlign.docx) | 1 / 1 / 1 | 15 / 15 | 0 / 0 | Top, middle and bottom cell alignment |
| [`VariousPictures.docx`](../../testdata/office/VariousPictures.docx) | 1 / 1 / 1 | 49 / 49 | 0 / 0 | Five picture placements including WMF and EMF without placeholder text |
| [`54542_cropped_bitmap.pptx`](../../testdata/office/54542_cropped_bitmap.pptx) | 1 / 1 / 1 | 0 / 0 | 0 / 0 | Bitmap crops and bounds |
| [`backgrounds.pptx`](../../testdata/office/backgrounds.pptx) | 4 / 4 / 4 | 130 / 130 | 0 / 0 | Four slide backgrounds, gradients, transparency and tiling |
| [`bar-chart.pptx`](../../testdata/office/bar-chart.pptx) | 1 / 1 / 1 | 54 / 54 | 0 / 0 | Columns, category labels and legend |
| [`bug64693.pptx`](../../testdata/office/bug64693.pptx) | 1 / 1 / 1 | 33 / 39 | 6 / 0 | Chinese embedded object preview. 新建文本文档 appears once in extracted text and twice in the reference |
| [`layouts.pptx`](../../testdata/office/layouts.pptx) | 10 / 10 / 10 | 563 / 563 | 0 / 0 | Layout and placeholder inheritance across ten slides |
| [`pie-chart.pptx`](../../testdata/office/pie-chart.pptx) | 1 / 1 / 1 | 39 / 39 | 0 / 0 | Pie slices, categories and theme colors |
| [`sample_pptx_grouping_issues.pptx`](../../testdata/office/sample_pptx_grouping_issues.pptx) | 1 / 1 / 1 | 0 / 0 | 0 / 0 | Relative coordinates in grouped shapes |
| [`SampleShow.pptx`](../../testdata/office/SampleShow.pptx) | 2 / 2 / 2 | 181 / 181 | 0 / 0 | Titles, subtitles, bullets and theme fonts |
| [`shapes.pptx`](../../testdata/office/shapes.pptx) | 6 / 6 / 6 | 280 / 280 | 0 / 0 | Arrows, connectors and groups. Graphics-only slides 3 and 6 are visible |
| [`smartart-simple.pptx`](../../testdata/office/smartart-simple.pptx) | 1 / 1 / 1 | 241 / 241 | 0 / 0 | SmartArt text restored, increasing searchable characters from 99 to 241 |
| [`table-with-theme.pptx`](../../testdata/office/table-with-theme.pptx) | 1 / 1 / 1 | 18 / 18 | 0 / 0 | Themed table with borders and text |
| [`WithMaster.pptx`](../../testdata/office/WithMaster.pptx) | 2 / 2 / 2 | 132 / 132 | 0 / 0 | Static master text restored on both slides, increasing searchable characters from 70 to 132 |
| [`49156.xlsx`](../../testdata/office/49156.xlsx) | 2 / 2 / 2 | 275 / 275 | 0 / 0 | Breaks, cached results and Page 2 of 2 |
| [`49273.xlsx`](../../testdata/office/49273.xlsx) | 5 / 5 / 4 | 348 / 347 | 0 / 1 | Chinese numerals, dates, fractions and borders. One clipped d differs. Version 26 also displays hash marks |
| [`BubbleChart.xlsx`](../../testdata/office/BubbleChart.xlsx) | 2 / 2 / 2 | 62 / 61 | 5 / 6 | Three positive bubbles, hidden negatives, no major gridlines and full tick 10 on p. 2. Legend and tick text differ in the reference |
| [`Log2Scatter.xlsx`](../../testdata/office/Log2Scatter.xlsx) | 1 / 1 / 1 | 66 / 63 | 0 / 3 | Log ticks 2, 4 and 8 and lines between adjacent valid points. Default paper differs |
| [`NumberFormatTests.xlsx`](../../testdata/office/NumberFormatTests.xlsx) | 8 / 9 / 8 | 10471 / 10654 | 183 / 0 | Checked 1,314 non-empty saved values by cell. Version 7 adds a page. Version 26 also has eight |
| [`PercentStackedArea.xlsx`](../../testdata/office/PercentStackedArea.xlsx) | 1 / 1 / 1 | 134 / 134 | 0 / 0 | Percentage stacked area chart. Default paper differs |
| [`picture-and-shape-same-size.xlsx`](../../testdata/office/picture-and-shape-same-size.xlsx) | 1 / 1 / 1 | 52 / 52 | 0 / 0 | Picture overlays a blue vector shape of the same size |
| [`RadarFilled.xlsx`](../../testdata/office/RadarFilled.xlsx) | 1 / 1 / 1 | 131 / 131 | 0 / 0 | Solid blue over red, legend and outer tick. Default paper differs |
| [`SampleSS.xlsx`](../../testdata/office/SampleSS.xlsx) | 2 / 2 / 2 | 131 / 131 | 0 / 0 | Two worksheets, bold blue text on yellow on p. 2 |
| [`ShrinkToFit.xlsx`](../../testdata/office/ShrinkToFit.xlsx) | 1 / 1 / 1 | 43 / 43 | 0 / 0 | Cell text fits at reduced font size |
| [`simple-monthly-budget.xlsx`](../../testdata/office/simple-monthly-budget.xlsx) | 1 / 2 / 2 | 504 / 593 | 90 / 1 | Income, expenses and 62% data bar. Excludes the tip marked as non-printing |
| [`stress020.xlsx`](../../testdata/office/stress020.xlsx) | 3 / 3 / 4 | 1937 / 1938 | 1 / 0 | Merged Chinese heading stays bold across both panes and keeps 月 once. Page 3 has November and December. Reference repeats a character across the break |
| [`WithChartSheet.xlsx`](../../testdata/office/WithChartSheet.xlsx) | 9 / 9 / 9 | 2304 / 2471 | 371 / 204 | Three year groups, eight columns and plot fill. Pivot cells use stored values with General formatting. Reference adds dollar signs and rotates labels |
| [`WithVariousData.xlsx`](../../testdata/office/WithVariousData.xlsx) | 1 / 1 / 1 | 217 / 217 | 0 / 0 | Mixed data, long text and hyperlinks |
