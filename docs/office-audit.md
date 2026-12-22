# Office 打印 PDF 逐份核对

简体中文 · [English](en/office-audit.md)

2026 年 12 月的本地回归覆盖 82 份文件、422 页。全部页面都有可见内容，404 页可提取文字，18 页只有图形或图片。六种格式都含中文样本。验收截至提交给本地模拟 IPP 打印机的 PDF，未使用实体打印机或原版 Microsoft Office。

| 范围 | 文件数 | 打印页数 | 与 7 版页数相同 | 与 26 版页数相同 | 两版均无法直接打开 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 原有 DOC、XLS、PPT | 43 | 337 | 40 | 39 | 2 |
| 补充中文 DOC、XLS、PPT | 3 | 3 | 3 | 3 | 0 |
| DOCX、XLSX、PPTX | 36 | 82 | 33 | 31 | 1 |
| 总计 | 82 | 422 | 76 | 73 | 3 |

| 格式 | 文件数 | 页数 | 有可提取文字的页数 |
| --- | ---: | ---: | ---: |
| DOC | 13 | 38 | 38 |
| XLS | 18 | 45 | 43 |
| PPT | 15 | 257 | 245 |
| DOCX | 10 | 13 | 13 |
| XLSX | 14 | 38 | 38 |
| PPTX | 12 | 31 | 27 |

## 核对方法

- 在 Linux 上使用 Noto Sans SC 和转换库的内置字体。原生与浏览器使用同一套代码和资源。用 `make test-docconvert-parity` 逐页核对尺寸、文字和 72 DPI 渲染。CUPS Web 的 `make test-office-print` 将转换接口的 PDF 与定时任务经 IPP 提交的 PDF 逐页渲染比对。
- 另在无头 Chromium 143.0.7499.0 中用前端转换函数加载生产构建的 Worker、WASM 和压缩字体资源。分别经静态测试服务器与 Go 后端的嵌入文件服务加载资源，两轮均覆盖 82 份文件。用 PyMuPDF 比较 422 页的纸张尺寸、提取文字和 72 DPI 彩色渲染，均与原生输出一致。两批六种格式的混合拼版共 13 张 A4，原生与 Worker 输出也逐页一致。
- 73 份文档收到 `layout_changed`，其余 9 份无警告。此提示表示采用了可能影响版式的转换步骤。它与下表的独立参考页数比较是两项不同的检查。18 页纯图形内容已逐页列入自动化测试，另 404 页都要求有可提取文字。
- 5 份文件使用内置的中文粗体。测试检查其中 6 页的指定文字是否使用嵌入粗体，并且只出现一次。在 Chromium 中模拟可选粗体文件返回 404，`sample_zh.docx` 仍保留一页及全部 355 个非空白字符，并提示检查版式。
- 独立参考使用 LibreOffice 7.3.2 和 26.8.3.1 直接导出，安装了 Liberation、Carlito、Caladea 和 Noto Sans SC 等字体。另用 PyMuPDF 1.28.2 以 72 DPI 灰度渲染页面，检查可见内容、页面边缘、纸张尺寸、图像和提取文字。图表跨页时需看裁剪后的实际渲染，PDF 文字层可能包含不可见的部分。
- 下表的页数按 **Go / 7 版 / 26 版** 排列。字符数按 **Go / 7 版** 排列，去除空白后按 Unicode 字符计数。差额统计两份 PDF 中各字符的多余次数，按 **7 版 / Go** 排列，不比较顺序。日期域与文件路径会随环境变化。破折号表示原件未生成参考。页数和字符频次相同仍可能有字形、位置、颜色或绘图差异。

## 参考差异与补充核对

两版均可打开 79 份，其中 72 份与 Go 页数三方一致。其余 7 份逐项核对如下。

- `newsslid.doc` 保存了 13 页分页信息。已核对每页标题，保留文档的窄体字与分页。两版参考均排成 17 页。
- `testEXCEL_3.xls` 第 2 页保留 United States 标题以及 Fresh 和 Processed 两列。两页文字与 7 版逐页一致，26 版排成一页。三份 PDF 均有 863 个非空白字符。
- `stress009.docx` 文档属性记录了两页。Go 与 7 版均输出两页，保留了页眉图片。文档上次排版时记录的换页位置在“无限次数的数据读取操作”之前，这一行在 Go 与 7 版中仍位于第一页。26 版另有一页仅提取到页眉页脚文字。
- `49273.xlsx` 和 `stress020.xlsx` 涉及中文列宽、合并单元格和跨页标题。两版参考分页不同。已核对中文日期与金额，以及 1 月到 12 月的表头，合并标题跨页处的字形只印一次。
- `NumberFormatTests.xlsx` 按行核对两个工作表的 10 和 1,304 个非空保存值。7 版多一页，26 版页数与 Go 相同。另在副本上为未指定纸张的工作表设置 A4，两版参考仍分别为 9 页和 8 页。此检查不验证公式重新计算。
- `simple-monthly-budget.xlsx` 的数据输入提示框设有 `fPrintsWithSheet="0"`。输出保留预算、图表和数据条，跳过提示框。两版参考都将提示框放在第 2 页。仅从副本移除提示框后，7 版变为一页，26 版的第二页不再含文字。

另有三份原件无法直接生成参考。对 `backgrounds.ppt` 和 `pictures.ppt` 使用 Apache POI HSLF 5.4.1 读取幻灯片、填充和图片位置，另行打开提取的矢量图片核对内容。POI 预览中部分背景的铺法和渐变不同，且未画出 `pictures.ppt` 第 4、5 页的 PICT 和 EMF 图片，因此只用它核对对象记录。对 `sample_zh.docx` 只在临时副本补齐包类型和关系，不改正文与编号 XML。26 版导出一页，去除空白后的 355 个字符与 Go 按顺序完全相同。三份文件仍缺直接导出的参考 PDF。

`Log2Scatter.xlsx`、`PercentStackedArea.xlsx` 和 `RadarFilled.xlsx` 未指定纸张，Go 默认 A4，两版参考默认 Letter。在副本中指定 A4 后，三者的纸张尺寸一致。

[复测方法](conversion-regression.md) · [旧版样本来源及许可](../testdata/legacy/SOURCES.md) · [现代样本来源及许可](../testdata/office/SOURCES.md)

## 原有旧版样本

| 文件 | 页数 | 字符数 | 差额 | 核对项或差异 |
| --- | ---: | ---: | ---: | --- |
| [`FloatingPictures.doc`](../testdata/legacy/FloatingPictures.doc) | 8 / 8 / 8 | 8393 / 8346 | 41 / 88 | 第 2 页阴影、轮廓、浮雕和凹雕文字各可搜索一次。第 3 页保留 0.5 磅字符边框。第 4 页三张行内图，第 6 至 7 页表格。第 7 页打印图显示完整 12 个月。旋转、颜色、日期域和符号有差异 |
| [`footnote.doc`](../testdata/legacy/footnote.doc) | 1 / 1 / 1 | 35 / 35 | 0 / 0 | 脚注标号和正文 |
| [`Lists.doc`](../testdata/legacy/Lists.doc) | 2 / 2 / 2 | 483 / 483 | 16 / 16 | 多级列表第 1 页保留 OL 2.2.3。参考提取私用区项目符号 |
| [`newsslid.doc`](../testdata/legacy/newsslid.doc) | 13 / 17 / 17 | 2738 / 2759 | 133 / 112 | 13 个页首标题与保存的分页一致。两版参考折行后均为 17 页 |
| [`PngPicture.doc`](../testdata/legacy/PngPicture.doc) | 1 / 1 / 1 | 35 / 35 | 0 / 0 | PNG 图片与正文 |
| [`SampleDoc.doc`](../testdata/legacy/SampleDoc.doc) | 2 / 2 / 2 | 105 / 105 | 0 / 0 | 两页正文、分页 |
| [`simple-table.doc`](../testdata/legacy/simple-table.doc) | 1 / 1 / 1 | 189 / 189 | 0 / 0 | 单元格内容和边线 |
| [`table-merges.doc`](../testdata/legacy/table-merges.doc) | 1 / 1 / 1 | 11 / 11 | 0 / 0 | 合并单元格与行边界 |
| [`word2.doc`](../testdata/legacy/word2.doc) | 4 / 4 / 4 | 5390 / 5386 | 0 / 4 | 表格与页脚。四处行尾 Y 来自源文档，参考未提取 |
| [`Word6.doc`](../testdata/legacy/Word6.doc) | 1 / 1 / 1 | 35 / 35 | 0 / 0 | Word 6 字体和正文 |
| [`Word6_sections2.doc`](../testdata/legacy/Word6_sections2.doc) | 2 / 2 / 2 | 3178 / 3224 | 84 / 38 | 两页共 56 行正文折行一致。参考刷新页脚路径 |
| [`Word95.doc`](../testdata/legacy/Word95.doc) | 1 / 1 / 1 | 113 / 113 | 0 / 0 | 段落和字号 |
| [`backgrounds.ppt`](../testdata/legacy/backgrounds.ppt) | 4 / — / — | 0 / — | — | 图像、图案、纹理和渐变背景，用 POI 交叉检查 |
| [`basic_test_ppt_file.ppt`](../testdata/legacy/basic_test_ppt_file.ppt) | 2 / 2 / 2 | 133 / 133 | 0 / 0 | 两页标题和正文 |
| [`bug55902-mixedFontChineseCharacters.ppt`](../testdata/legacy/bug55902-mixedFontChineseCharacters.ppt) | 1 / 1 / 1 | 41 / 41 | 0 / 0 | 中英文字形与混合字体 |
| [`bullets.ppt`](../testdata/legacy/bullets.ppt) | 2 / 2 / 2 | 221 / 221 | 0 / 0 | 两页列表和项目符号 |
| [`ecdl-paris.ppt`](../testdata/legacy/ecdl-paris.ppt) | 16 / 16 / 16 | 3943 / 3878 | 107 / 172 | 母版、动态日期、页码和项目符号。日期格式不同 |
| [`ecdl-paris2001.ppt`](../testdata/legacy/ecdl-paris2001.ppt) | 16 / 16 / 16 | 3943 / 3895 | 65 / 113 | 母版页脚、日期和符号。检查页码与页脚无重叠 |
| [`pictures.ppt`](../testdata/legacy/pictures.ppt) | 5 / — / — | 0 / — | — | 前两张图片分别为 192 × 176 磅和 130 × 92 磅，后三张矢量图的图框均为 200 × 200 磅 |
| [`PowerPoint4.pp40.ppt`](../testdata/legacy/PowerPoint4.pp40.ppt) | 87 / 87 / 87 | 9040 / 9796 | 756 / 0 | 问答标题和内容框。参考多提取 86 个重复标题 |
| [`PPT95.ppt`](../testdata/legacy/PPT95.ppt) | 42 / 42 / 42 | 7927 / 7927 | 123 / 123 | 配色、粗斜体和项目符号。参考提取控制符，第 27、41 页均为图形页 |
| [`SampleShow.ppt`](../testdata/legacy/SampleShow.ppt) | 2 / 2 / 2 | 181 / 181 | 0 / 0 | 标题、副标题、弯引号和绿色斜体。Calibri 使用 Carlito，列表符号粗细与参考有差异 |
| [`table_test.ppt`](../testdata/legacy/table_test.ppt) | 1 / 1 / 1 | 0 / 0 | 0 / 0 | 检查可见的表格线，无可提取文字 |
| [`unc-oxford.ppt`](../testdata/legacy/unc-oxford.ppt) | 38 / 38 / 38 | 11428 / 10855 | 212 / 785 | 标题和副标题分离。母版页脚、日期格式和符号有差异 |
| [`unc-oxford2001.ppt`](../testdata/legacy/unc-oxford2001.ppt) | 38 / 38 / 38 | 11428 / 11289 | 140 / 279 | 母版文字、页码与项目符号，页脚提取有差异 |
| [`WithMaster.ppt`](../testdata/legacy/WithMaster.ppt) | 2 / 2 / 2 | 132 / 132 | 0 / 0 | 两页母版文字、Calibri 替代字体和粗斜体 |
| [`44010-TwoCharts.xls`](../testdata/legacy/44010-TwoCharts.xls) | 3 / 3 / 3 | 462 / 462 | 0 / 0 | 首页绿色底纹、边框与粗体，另两页图表的刻度精度、图例和轴标题 |
| [`BubbleChart.xls`](../testdata/legacy/BubbleChart.xls) | 2 / 2 / 2 | 62 / 63 | 1 / 0 | 正气泡大小，负值隐藏，主网格线关闭，次页印出完整刻度 10。参考多一个 0 |
| [`LogScatter.xls`](../testdata/legacy/LogScatter.xls) | 1 / 1 / 1 | 78 / 78 | 0 / 0 | 对数刻度、横向主网格线、4 个菱形标记、3 段 2.25 磅连线及右侧图例 |
| [`PercentStackedArea.xls`](../testdata/legacy/PercentStackedArea.xls) | 1 / 1 / 1 | 134 / 134 | 0 / 0 | 百分比轴和堆积区域。右侧图例从上到下与色带次序一致 |
| [`RadarFilled.xls`](../testdata/legacy/RadarFilled.xls) | 1 / 1 / 1 | 131 / 131 | 0 / 0 | 蓝色实心多边形叠在红色上，右侧图例从 Baseline 开始。保留外圈刻度 |
| [`reviews.xls`](../testdata/legacy/reviews.xls) | 12 / 12 / 12 | 18205 / 18037 | 591 / 759 | 窄列裁切、日期和页眉页脚有差异。按实际渲染检查列边界 |
| [`SampleSS.xls`](../testdata/legacy/SampleSS.xls) | 2 / 2 / 2 | 131 / 131 | 0 / 0 | 两张工作表，第 2 页黄底蓝色粗体 |
| [`SimpleChart.xls`](../testdata/legacy/SimpleChart.xls) | 2 / 2 / 2 | 286 / 286 | 67 / 67 | 15 个日期刻度，次页图例。保留来源日期格式，默认系列名与参考不同 |
| [`SimpleScatterChart.xls`](../testdata/legacy/SimpleScatterChart.xls) | 2 / 2 / 2 | 94 / 94 | 0 / 0 | 两页均有 7 个纵向和 9 个横向网格位置。5 磅青色圆点在零点处完整，不连线。底部图例与右缘刻度可见 |
| [`SimpleWithImages.xls`](../testdata/legacy/SimpleWithImages.xls) | 2 / 2 / 2 | 0 / 0 | 0 / 0 | 两页图像，无可提取文字 |
| [`SimpleWithPrintArea.xls`](../testdata/legacy/SimpleWithPrintArea.xls) | 1 / 1 / 1 | 16 / 16 | 0 / 0 | 仅打印保存的区域 |
| [`StackedLine.xls`](../testdata/legacy/StackedLine.xls) | 1 / 1 / 1 | 121 / 121 | 0 / 0 | 堆积折线、保存的线宽、右侧图例与分类轴 |
| [`testArraysAndTables.xls`](../testdata/legacy/testArraysAndTables.xls) | 1 / 1 / 1 | 403 / 403 | 0 / 0 | 保存的数组公式结果和表格 |
| [`testEXCEL_3.xls`](../testdata/legacy/testEXCEL_3.xls) | 2 / 2 / 1 | 863 / 863 | 0 / 0 | 第 2 页的 United States 标题和两列数据保持在一起，两页文字与 7 版逐页一致 |
| [`testEXCEL_4.xls`](../testdata/legacy/testEXCEL_4.xls) | 9 / 9 / 9 | 9956 / 9957 | 1 / 0 | 粗体和边框。第 4 页末的 employment r 在第 9 页接续 eturns.，7 版多提取一个 e |
| [`testEXCEL_5.xls`](../testdata/legacy/testEXCEL_5.xls) | 1 / 1 / 1 | 248 / 248 | 0 / 0 | 标题和三列小标题均为带下划线的粗体，保留美元符号和括号 |
| [`testEXCEL_95.xls`](../testdata/legacy/testEXCEL_95.xls) | 1 / 1 / 1 | 248 / 248 | 0 / 0 | 旧版 BIFF 的货币格式及四处带下划线的粗体标题 |

## 补充旧版中文样本

| 文件 | 页数 | 字符数 | 差额 | 核对项或差异 |
| --- | ---: | ---: | ---: | --- |
| [`TestChineseProperties.doc`](../testdata/legacy/TestChineseProperties.doc) | 1 / 1 / 1 | 192 / 192 | 0 / 0 | “世界雅虎”使用嵌入粗体，可搜索一次 |
| [`bug55030.ppt`](../testdata/legacy/bug55030.ppt) | 1 / 1 / 1 | 9 / 9 | 0 / 0 | 中文标题“平抛运动的分解演示”使用嵌入粗体 |
| [`chinese-provinces.xls`](../testdata/legacy/chinese-provinces.xls) | 1 / 1 / 1 | 51 / 50 | 0 / 1 | 三处中文地名完整。窄列末尾英文裁切相差一个字符 |

## 现代 Office

| 文件 | 页数 | 字符数 | 差额 | 核对项或差异 |
| --- | ---: | ---: | ---: | --- |
| [`ComplexNumberedLists.docx`](../testdata/office/ComplexNumberedLists.docx) | 1 / 1 / 1 | 223 / 223 | 0 / 0 | 多级编号和列表次序 |
| [`headerFooter.docx`](../testdata/office/headerFooter.docx) | 1 / 1 / 1 | 44 / 44 | 0 / 0 | 正文、页眉与页脚 |
| [`NumberingWOverrides.docx`](../testdata/office/NumberingWOverrides.docx) | 1 / 1 / 1 | 36 / 36 | 0 / 0 | 编号覆盖、延续和重启，字符频次与参考一致 |
| [`sample_zh.docx`](../testdata/office/sample_zh.docx) | 1 / — / — | 355 / — | — | 中文粗体标题、中英混排和多倍行距。两列表头起点相距 150 磅，符合原稿的 3000 twips。补齐包元数据后的参考与输出文字逐字一致 |
| [`SampleDoc.docx`](../testdata/office/SampleDoc.docx) | 2 / 2 / 2 | 105 / 105 | 0 / 0 | 两页正文和分页 |
| [`SimpleHeadThreeColFoot.docx`](../testdata/office/SimpleHeadThreeColFoot.docx) | 2 / 2 / 2 | 295 / 295 | 0 / 0 | 页脚中栏居中于 306 磅，首页正文末行与参考相差约 1 磅 |
| [`stress009.docx`](../testdata/office/stress009.docx) | 2 / 2 / 3 | 1685 / 1685 | 15 / 15 | 中文粗体、自动段距和列表间距。每页两条浅灰色标题底纹，页码为 1 和 2。7 版两页的缓存页码均为 1 |
| [`table_footnotes.docx`](../testdata/office/table_footnotes.docx) | 1 / 1 / 1 | 23 / 23 | 0 / 0 | 表格脚注标号与脚注正文同一行 |
| [`TestTableCellAlign.docx`](../testdata/office/TestTableCellAlign.docx) | 1 / 1 / 1 | 15 / 15 | 0 / 0 | 单元格顶端、居中和底端对齐 |
| [`VariousPictures.docx`](../testdata/office/VariousPictures.docx) | 1 / 1 / 1 | 49 / 49 | 0 / 0 | 五个图片位置，含 WMF、EMF，未出现文本占位符 |
| [`54542_cropped_bitmap.pptx`](../testdata/office/54542_cropped_bitmap.pptx) | 1 / 1 / 1 | 0 / 0 | 0 / 0 | 位图裁剪与边界 |
| [`backgrounds.pptx`](../testdata/office/backgrounds.pptx) | 4 / 4 / 4 | 130 / 130 | 0 / 0 | 四页背景、渐变、透明度与平铺 |
| [`bar-chart.pptx`](../testdata/office/bar-chart.pptx) | 1 / 1 / 1 | 54 / 54 | 0 / 0 | 柱形图、分类标签和图例 |
| [`bug64693.pptx`](../testdata/office/bug64693.pptx) | 1 / 1 / 1 | 33 / 39 | 6 / 0 | 中文嵌入对象预览。标题“新建文本文档”只提取一次，参考为两次 |
| [`layouts.pptx`](../testdata/office/layouts.pptx) | 10 / 10 / 10 | 563 / 563 | 0 / 0 | 10 页布局与占位框继承 |
| [`pie-chart.pptx`](../testdata/office/pie-chart.pptx) | 1 / 1 / 1 | 39 / 39 | 0 / 0 | 饼图、分类与主题色 |
| [`sample_pptx_grouping_issues.pptx`](../testdata/office/sample_pptx_grouping_issues.pptx) | 1 / 1 / 1 | 0 / 0 | 0 / 0 | 组合图形的相对坐标 |
| [`SampleShow.pptx`](../testdata/office/SampleShow.pptx) | 2 / 2 / 2 | 181 / 181 | 0 / 0 | 标题、副标题、项目符号与主题字体 |
| [`shapes.pptx`](../testdata/office/shapes.pptx) | 6 / 6 / 6 | 280 / 280 | 0 / 0 | 箭头、连接线与组合形状。第 3、6 页可见且不含文字 |
| [`smartart-simple.pptx`](../testdata/office/smartart-simple.pptx) | 1 / 1 / 1 | 241 / 241 | 0 / 0 | 图示内文字恢复，可搜索字符由 99 增至 241 |
| [`table-with-theme.pptx`](../testdata/office/table-with-theme.pptx) | 1 / 1 / 1 | 18 / 18 | 0 / 0 | 主题表格、边框和文字 |
| [`WithMaster.pptx`](../testdata/office/WithMaster.pptx) | 2 / 2 / 2 | 132 / 132 | 0 / 0 | 两页静态母版文字恢复，可搜索字符由 70 增至 132 |
| [`49156.xlsx`](../testdata/office/49156.xlsx) | 2 / 2 / 2 | 275 / 275 | 0 / 0 | 分页、公式结果和页码 Page 2 of 2 |
| [`49273.xlsx`](../testdata/office/49273.xlsx) | 5 / 5 / 4 | 348 / 347 | 0 / 1 | 中文数字、日期、分数和边框。窄列裁切相差一个 d，26 版另有井号占位 |
| [`BubbleChart.xlsx`](../testdata/office/BubbleChart.xlsx) | 2 / 2 / 2 | 62 / 61 | 5 / 6 | 三个正气泡、负值隐藏、主网格线关闭，第 2 页完整刻度 10，参考的图例和刻度文字有差异 |
| [`Log2Scatter.xlsx`](../testdata/office/Log2Scatter.xlsx) | 1 / 1 / 1 | 66 / 63 | 0 / 3 | 对数轴保留 2、4、8 及相邻有效点连线，默认纸张不同 |
| [`NumberFormatTests.xlsx`](../testdata/office/NumberFormatTests.xlsx) | 8 / 9 / 8 | 10471 / 10654 | 183 / 0 | 按单元格核对 1,314 个非空保存值。7 版多一页，26 版同为 8 页 |
| [`PercentStackedArea.xlsx`](../testdata/office/PercentStackedArea.xlsx) | 1 / 1 / 1 | 134 / 134 | 0 / 0 | 百分比堆积面积图，默认纸张不同 |
| [`picture-and-shape-same-size.xlsx`](../testdata/office/picture-and-shape-same-size.xlsx) | 1 / 1 / 1 | 52 / 52 | 0 / 0 | 图片覆盖同尺寸的蓝色矢量图形 |
| [`RadarFilled.xlsx`](../testdata/office/RadarFilled.xlsx) | 1 / 1 / 1 | 131 / 131 | 0 / 0 | 蓝色实心多边形叠在红色上，图例与外圈刻度。默认纸张不同 |
| [`SampleSS.xlsx`](../testdata/office/SampleSS.xlsx) | 2 / 2 / 2 | 131 / 131 | 0 / 0 | 两张工作表，第 2 页黄底蓝色粗体 |
| [`ShrinkToFit.xlsx`](../testdata/office/ShrinkToFit.xlsx) | 1 / 1 / 1 | 43 / 43 | 0 / 0 | 缩小字号后完整显示单元格内容 |
| [`simple-monthly-budget.xlsx`](../testdata/office/simple-monthly-budget.xlsx) | 1 / 2 / 2 | 504 / 593 | 90 / 1 | 收入、支出、62% 数据条。排除标记为不打印的提示框 |
| [`stress020.xlsx`](../testdata/office/stress020.xlsx) | 3 / 3 / 4 | 1937 / 1938 | 1 / 0 | 跨页中文标题两侧都保留粗体，只输出一次“月”，第 3 页有 11 月和 12 月。参考在分页处重复提取一个字 |
| [`WithChartSheet.xlsx`](../testdata/office/WithChartSheet.xlsx) | 9 / 9 / 9 | 2304 / 2471 | 371 / 204 | 图表页 3 组年份、8 根柱和绘图区填色。按常规格式保留透视表保存值，参考另加美元符号且旋转标签 |
| [`WithVariousData.xlsx`](../testdata/office/WithVariousData.xlsx) | 1 / 1 / 1 | 217 / 217 | 0 / 0 | 混合数据、长文字和超链接 |
