# OpenDocument 打印结果对照

简体中文 · [English](en/odf-audit.md)

2026 年 12 月实测 38 份文件，共 91 页。原生 Go 和浏览器 worker 使用精简字体构建及相同的 Noto Sans SC 兜底字体，输出逐页一致。与 LibreOffice 7.4.7.2 导出的 PDF 相比，每份文件页数相同，22 份的规范化文字顺序相同，忽略顺序后有 31 份的逐字符计数相同。91 页的 72 DPI 渲染结果存在像素差异。

三份 `sample.od*` 位于 [testdata/office](../testdata/office/)。复测其余样本时，用 LibreOffice 把该目录中的 DOCX、XLSX 和 PPTX 分别另存为同名 ODT、ODS 和 ODP。跳过仅含两个 XML 部件的合成样本 `sample_zh.docx`，本次使用的 LibreOffice 版本无法打开它。将得到的 OpenDocument 文件导出为 PDF，按 `文件名.原扩展名.pdf` 命名。按[参考 PDF 对照](conversion-regression.md)使用 `-tags minimal_fonts` 和 `-reference-dir` 复测。

表中字符差异由 Go PDF 解析器提取，裁剪区域里的字形、项目符号替换和编码差异都会影响计数。另用 PyMuPDF 提取并忽略空白字符，31 份文件的逐字符计数相同。`NumberFormatTests.ods` 和 `stress020.ods` 的参考 PDF 在相邻两页重复导出了部分边界字形。`stress009.odt` 的项目符号编码不同。最后三列统计有差异的页数。

另有四份样本的字符计数需要结合原文判断。`BubbleChart.ods` 的参考图表标题在下一页重复了末尾的 `s`。`49273.ods` 的合并区域边缘多提取到一个 `d`。`RadarFilled.ods` 的数值一致，自动刻度间隔分别为 2 和 4。`bug64693.odp` 的对象名在参考 PDF 中为乱码，转换器输出可读的中文。

只有 `WithChartSheet.ods` 第 10 页的尺寸差异超过 0.03 磅。图表工作表指定横向，未写明纸张尺寸。转换器保留横向，LibreOffice 导出了纵向页面。其余 90 页的单页平均灰度绝对误差中位数为 0.96%，最大值为 `shapes.odp` 第 4 页的 9.05%。用 PyMuPDF 以 72 DPI 输出灰度图，像素尺寸不同时用双线性插值将参考图缩放到相同尺寸，按 255 归一化。空白背景也计入平均值，文字和图形仍需单独核对。

| 文件 | 页数 | 缺少字符 | 新增字符 | 尺寸差异 | 文字顺序差异 | 像素差异 |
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
