# 格式兼容性与已知限制

简体中文 · [English](en/format-compatibility.md)

原生 Go 和浏览器 WASM 共用转换实现。回归测试检查生成的 PDF 和代表性文字。与原程序或独立参考 PDF 的版式验收还需核对分页、字体、图形和文字提取。复测方法见[转换回归与参考 PDF](conversion-regression.md)。

[Office 打印 PDF 逐份核对](office-audit.md)

OpenDocument 转换读取包内 XML、嵌入的 TrueType 字体及静态资源。支持 LibreOffice 使用 PBKDF2 和 SHA-256 起始密钥的 AES-256-CBC 加密包，其他加密方式可能无法打开。输出 PDF 未加密。转换过程不执行宏，不获取外部数据。

## 按格式查看

| 格式 | 当前限制与待验收场景 |
| --- | --- |
| ODT | 可排版段落、样式、分节、列表、表格、页眉、脚注、链接、图片和公式。竖排、双向文字、修订标记、复杂分栏和高级 MathML 仍需核对。 |
| ODS | 支持打印区域、重复标题、合并、样式、图表和本地公式。计算器覆盖部分 OpenFormula，无法计算时采用缓存结果并提示，缺少结果则需要复核。检查跨页文字、条件格式图标和图表标签。透视表使用已保存的数据。 |
| ODP | 支持母版、文本、表格、图片、形状和图表。可选打印隐藏页和备注。媒体和效果按静态页面处理。检查自定义几何、渐变、阴影及没有预览图的对象。 |
| DOCX | 已检查中西文字体、分段间距、三栏页脚、页眉图片、列表编号、表格列宽、表格脚注和多种图片。浮动对象环绕、复杂分节以及缺少原字体时的分页仍需预览。 |
| DOC（Word 6、95、97 及以后） | 字体替换可能改变折行和段距。混合编码、Word 6/95 列表、带表格或图片的脚注和尾注、分栏中的浮动图文，以及链接或溢出的文本框仍需补充样本。 |
| 平面 DOC（Windows Word 1.x/2.0） | 已覆盖正文、基本分节、文字页眉页脚和分页。原字体外观、字符颜色、复杂边框、表格、图片和注释仍待补齐。Word 1.x 和快速保存的正文顺序主要由合成记录测试覆盖。 |
| XLS / XLSX | 打印区域、标题行列与合并单元格或绘图对象跨页组合仍需验收。打印批注、图表页页眉页脚、部分控件、三维图表和双轴图表仍有覆盖缺口。早期 BIFF2–4 还需对照原程序的打印输出。 |
| PPT / PPTX | 母版继承、嵌入图元文字及复杂绘图效果仍有覆盖缺口。PPT 2.0–4.0 尤其需要复核组级效果、OLE 预览、部分 QuickDraw 操作和替代字体字距。PowerPoint 2.0 和 3.0 已做外部样本验证，仓库仍缺可再分发的真实回归文件。 |
| OFD | 缺少内嵌字体时可能使用替代字体。嵌入字形缺少 Unicode 映射时，页面可保留字形外观，可搜索文字限于有映射的字符。 |
| PDF 修复 | Adobe-GB1 字体替换仅覆盖部分编码和字形。遇到缺少替代字形、未覆盖编码、表单、可选内容图层或需检查的批注外观时，这条修复路径会返回错误。WinAnsi 替换对符号字体和无法识别的字形仍有缺口。 |

PPTX 组合按子坐标空间转换。对 WPS 导出的八分之一磅和二十分之一磅坐标，转换器根据两轴比例识别单位并保留嵌套组合的缩放。支持向下和向右箭头的宽度和箭头长度调整。Wingdings 3 的 U+F022 和 Wingdings 2 的 U+F0D0 分别近似为 → 和 ×。缺少下标数字字形时用缩小并下移的数字绘制。

Office 转换的 `layout_changed` 提示适合用于安排版式复核。电子表格还可能报告 `missing_formula_result`，部分演示文稿可能报告 `external_images`，替代字体缺少字形时可能报告 `missing_glyphs`。

## 复测优先项

| 样本 | 已确认的结果与接下来要核对的内容 |
| --- | --- |
| [`SampleDoc.docx`](../testdata/office/SampleDoc.docx) | 两页文字完整。使用同一份 Arial Black 字体时，第 2 页连续三行的基线间距由 32.08 pt 修正为约 35.95 pt，LibreOffice 26.8.3.1 参考为约 35.90 pt。 |
| [`SimpleHeadThreeColFoot.docx`](../testdata/office/SimpleHeadThreeColFoot.docx) | 中栏以 306 磅为中心，右栏贴右页边距。标题使用 Caladea 粗体，段前与上段段后间距取较大值。首页正文末行基线与两版参考相差约 1 磅。 |
| [`Word6_sections2.doc`](../testdata/legacy/Word6_sections2.doc) | 两页正文共 3,110 个非空白字符。正文和续行缩进 36 磅，12 磅 Liberation Serif 行距约 13.80 磅。首页 33 行、次页 23 行折行均与两版参考一致。页脚保留存档路径。 |
| [`newsslid.doc`](../testdata/legacy/newsslid.doc) | Go 和 WASM 为 13 页，与源文件保存的分页缓存及逐页标题一致。LibreOffice 26.8.3.1 为 17 页，副标题换行和页脚有差异。原版 Word 打印结果待对照。 |
| [`FloatingPictures.doc`](../testdata/legacy/FloatingPictures.doc) | 第 2 页保留阴影、轮廓、浮雕和凹雕效果，文字各可搜索一次。第 3 页保留半磅字符边框。第 7 页优先使用 OLE 保存的打印图，完整显示 12 个月的名称。屏幕预览中的网格不在打印图中。旋转、颜色和日期域仍需对照原版 Word。 |
| [`testEXCEL_3.xls`](../testdata/legacy/testEXCEL_3.xls) | 第 2 页保留 United States 分组中的 Fresh 和 Processed 两列。两页文字与 LibreOffice 7.3.2 逐页一致，26.8.3.1 将表格排在一页。 |
| [`testEXCEL_4.xls`](../testdata/legacy/testEXCEL_4.xls) | 九页，保留粗体和边框。第 4 页和第 9 页分处左右两栏，跨栏文字 employment returns. 无重字或漏字。 |
| [`LogScatter.xls`](../testdata/legacy/LogScatter.xls) / [`Log2Scatter.xlsx`](../testdata/office/Log2Scatter.xlsx) | 横轴分别为以 10 和 2 为底的对数轴。两图都保留有效点之间的三段连线。旧 XLS 的标题为 18 磅粗体，2.25 磅宽线与菱形标记同时可见。 |
| [`RadarFilled.xls`](../testdata/legacy/RadarFilled.xls) / [`RadarFilled.xlsx`](../testdata/office/RadarFilled.xlsx) | 两图按图例顺序将蓝色 Baseline 叠在红色 Updated 上。旧版文件中关闭的黑色边线不影响填色。 |
| [`SimpleScatterChart.xls`](../testdata/legacy/SimpleScatterChart.xls) | Go 和 WASM 为两页，第一页是嵌入图表，第二页是独立图表。LibreOffice 26.8.3.1 在基础字体配置下为三页，加入 Carlito 和 Caladea 后为两页。两张图均按 [AxisLine](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/d59921dd-f25e-4572-9d6a-dee440bb2d67) 和 [LineFormat](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/1bff2562-3866-4b95-8a6b-f3fea1659f6d) 绘制主网格线，零点处的 5 磅圆点完整可见，无连线。已核对右缘刻度 1.2、外框和底部图例。第 2 页的图例比两版参考低约 29 磅。 |
| [`SampleSS.xls`](../testdata/legacy/SampleSS.xls) / [`SampleSS.xlsx`](../testdata/office/SampleSS.xlsx) | 第 2 页保留黄色单元格背景和蓝色粗体文字。Go、WASM 和 LibreOffice 26.8.3.1 参考 PDF 的页数与规范化文字一致。 |
| [`WithChartSheet.xlsx`](../testdata/office/WithChartSheet.xlsx) | 9 页。图表页按引用范围显示 8 根柱，保留绘图区底色、三个年份分组和两个合计栏。组内标签按文件的 `rot="0"` 和 `vert="horz"` 设置水平折行，参考为竖排。工作簿使用保存的数据，不刷新透视表。 |
| [`SampleShow.ppt`](../testdata/legacy/SampleShow.ppt) / [`SampleShow.pptx`](../testdata/office/SampleShow.pptx) | 旧 PPT 使用 Carlito 替代 Calibri，保留绿色斜体且无多余占位框边框。两种格式的弯引号可连续搜索。PPTX 标题继承垂直居中，副标题继承主题灰色，第 2 页项目符号与正文共用基线。旧 PPT 小字号项目符号的字重和第 2 页的文字提取顺序仍有差异。 |
| [`pictures.ppt`](../testdata/legacy/pictures.ppt) | 5 页，含 JPEG、PNG、WMF、PICT、EMF。两版 LibreOffice 都无法打开原件。用 Apache POI 读取各页对象和尺寸，单独打开图像核对内容。仍缺完整的独立打印 PDF。 |
| Macintosh PowerPoint 2.0 的 `Columbus` / `Leesme eerst` | 与 LibreOffice 26.8.3.1 参考分别同为 11 页和 1 页。参考页框更大，文字顺序和像素均有差异，Go 的 `Columbus` 少 8 个可见字符。 |
| [`hello.ofd`](../testdata/office/hello.ofd) | 换用与字宽匹配的楷体子集后，标题字形不再重叠。Go、WASM 和参考 PDF 均为 1 页、19 个非空白字符。 |
| `GBT_38540-2020.ofd` | 三端均为 12 页。Go 与 WASM 逐页保留源文件的全部 4,045 个可映射非空白字符，另有 5,144 个私用区字形引用以轮廓输出。参考 PDF 提取的 9,169 个字符包含自定义字体编码值。第 3 和 11 页用 MuPDF 检查字形和版式。 |

上表来自既有发布验收记录。[CUPS Web 历史记录](https://github.com/hanxi/cups-web/blob/516e387cc1ce5b500b869c75418ddfd33d22598f/docs/docker-build.md) · [OFD 源文件](https://github.com/zc310/ofd-fixtures/blob/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata/pdf2ofd/GBT_38540-2020.ofd) · [OFD 参考 PDF](https://github.com/zc310/ofd-fixtures/blob/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata/standards/GBT_38540-2020.pdf)
