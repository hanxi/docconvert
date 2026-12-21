# 格式兼容性与已知限制

简体中文 · [English](en/format-compatibility.md)

原生 Go 和浏览器 WASM 共用转换实现。回归测试检查生成的 PDF 和代表性文字。与原程序或独立参考 PDF 的版式验收还需核对分页、字体、图形和文字提取。复测方法见[转换回归与参考 PDF](conversion-regression.md)。

## 按格式查看

| 格式 | 当前限制与待验收场景 |
| --- | --- |
| DOCX | 代表性样本已通过转换和文字检查。与独立参考的字体度量、分页及图形排版仍需按文档核对。 |
| DOC（Word 6、95、97 及以后） | 字体替换可能改变折行和段距。混合编码、Word 6/95 列表、带表格或图片的脚注和尾注、分栏中的浮动图文，以及链接或溢出的文本框仍需补充样本。 |
| 平面 DOC（Windows Word 1.x/2.0） | 已覆盖正文、基本分节、文字页眉页脚和分页。原字体外观、字符颜色、复杂边框、表格、图片和注释仍待补齐。Word 1.x 和快速保存的正文顺序主要由合成记录测试覆盖。 |
| XLS / XLSX | 打印区域、标题行列与合并单元格或绘图对象跨页组合仍需验收。打印批注、图表页页眉页脚、部分控件、三维图表和双轴图表仍有覆盖缺口。早期 BIFF2–4 还需对照原程序的打印输出。 |
| PPT / PPTX | 母版继承、嵌入图元文字及复杂绘图效果仍有覆盖缺口。PPT 2.0–4.0 尤其需要复核组级效果、OLE 预览、部分 QuickDraw 操作和替代字体字距。PowerPoint 2.0 和 3.0 已做外部样本验证，仓库仍缺可再分发的真实回归文件。 |
| OFD | 缺少内嵌字体时可能使用替代字体。嵌入字形缺少 Unicode 映射时，页面可保留字形外观，可搜索文字限于有映射的字符。 |
| PDF 修复 | Adobe-GB1 字体替换仅覆盖部分编码和字形。遇到缺少替代字形、未覆盖编码、表单、可选内容图层或需检查的批注外观时，这条修复路径会返回错误。WinAnsi 替换对符号字体和无法识别的字形仍有缺口。 |

Office 转换的 `layout_changed` 提示适合用于安排版式复核。电子表格还可能报告 `missing_formula_result`，部分演示文稿可能报告 `external_images`，替代字体缺少字形时可能报告 `missing_glyphs`。

## 复测优先项

| 样本 | 已确认的结果与接下来要核对的内容 |
| --- | --- |
| [`SampleDoc.docx`](../testdata/office/SampleDoc.docx) | 两页文字完整。使用同一份 Arial Black 字体时，第 2 页连续三行的基线间距由 32.08 pt 修正为约 35.95 pt，LibreOffice 26.8.3.1 参考为约 35.90 pt。 |
| [`SimpleHeadThreeColFoot.docx`](../testdata/office/SimpleHeadThreeColFoot.docx) | 应用默认段落样式及空段落的行距和段后距后，第 1 页末行与参考的基线差由约 67 pt 缩小到约 2 pt。页眉、页脚的对齐仍有差异。 |
| [`Word6_sections2.doc`](../testdata/legacy/Word6_sections2.doc) | 旧发布版和候选均为两页，标题横线已恢复。第 1 页仍有折行、段距和缩进差异。页脚路径取值也不同，统计正文差异时应单独记录。 |
| [`newsslid.doc`](../testdata/legacy/newsslid.doc) | Go 和 WASM 为 13 页，与源文件保存的分页缓存及逐页标题一致。LibreOffice 26.8.3.1 为 17 页，副标题换行和页脚有差异。原版 Word 打印结果待对照。 |
| [`SimpleScatterChart.xls`](../testdata/legacy/SimpleScatterChart.xls) | Go 和 WASM 为两页，第一页是嵌入图表，第二页是独立图表。LibreOffice 26.8.3.1 在基础字体配置下为三页，加入 Carlito 和 Caladea 后为两页。系列标记已修复，仍需核对图表右缘、外框和图例位置。 |
| [`SampleSS.xlsx`](../testdata/office/SampleSS.xlsx) | 第 2 页保留黄色单元格背景和蓝色粗体文字。Go、WASM 和 LibreOffice 26.8.3.1 参考 PDF 的页数与规范化文字一致。 |
| [`WithChartSheet.xlsx`](../testdata/office/WithChartSheet.xlsx) | 仍为 9 页。第 1 页完整显示 `Electronics`，`2007` 表头和对应两列排在同一页，独立图表按保存的绝对锚点定位。透视表仍沿用缓存数值及单元格格式。 第 9 页的 8 个分类标签均完整显示，较长的标签换行后放在图表下方。 |
| [`SampleShow.ppt`](../testdata/legacy/SampleShow.ppt) / [`SampleShow.pptx`](../testdata/office/SampleShow.pptx) | 旧 PPT 的占位框边框和绿色斜体已修复，两种格式的弯引号可连续搜索。PPTX 标题继承垂直居中，副标题继承主题灰色，第 2 页项目符号与正文共用基线。旧 PPT 小字号项目符号的字重和第 2 页的文字提取顺序仍有差异。 |
| [`pictures.ppt`](../testdata/legacy/pictures.ppt) | 原生 Go 和 WASM 的 5 页逐页一致。LibreOffice 25.2.3.2 未能打开该文件，仍缺独立参考 PDF。 |
| Macintosh PowerPoint 2.0 的 `Columbus` / `Leesme eerst` | 与 LibreOffice 26.8.3.1 参考分别同为 11 页和 1 页。参考页框更大，文字顺序和像素均有差异，Go 的 `Columbus` 少 8 个可见字符。 |
| [`hello.ofd`](../testdata/office/hello.ofd) | 换用与字宽匹配的楷体子集后，标题字形不再重叠。Go、WASM 和参考 PDF 均为 1 页、19 个非空白字符。 |
| `GBT_38540-2020.ofd` | 三端均为 12 页。Go 与 WASM 逐页保留源文件的全部 4,045 个可映射非空白字符，另有 5,144 个私用区字形引用以轮廓输出。参考 PDF 提取的 9,169 个字符包含自定义字体编码值。第 3 和 11 页用 MuPDF 检查字形和版式。 |

上表来自既有发布验收记录。[CUPS Web 历史记录](https://github.com/hanxi/cups-web/blob/516e387cc1ce5b500b869c75418ddfd33d22598f/docs/docker-build.md) · [OFD 源文件](https://github.com/zc310/ofd-fixtures/blob/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata/pdf2ofd/GBT_38540-2020.ofd) · [OFD 参考 PDF](https://github.com/zc310/ofd-fixtures/blob/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata/standards/GBT_38540-2020.pdf)
