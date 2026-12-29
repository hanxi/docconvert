# 转换回归与参考 PDF

简体中文 · [English](en/conversion-regression.md)

## 原生 Go 和 WASM 一致性

在 `docconvert` 仓库根目录运行 `go test ./...`，验证本地样本和转换逻辑。在 CUPS Web 根目录使用 Go 1.26.1 和 Node.js 22 运行以下命令。工作流使用 CUPS Web 的 `go.mod` 固定转换库版本。

```sh
make test-docconvert-parity
```

该目标使用生产 worker 转换仓库样本。逐页比较页数、页面尺寸、可提取文字和 72 DPI 渲染，并检查 PDF 水印、修复和图像版。样本来源及许可见[旧版 Office](../testdata/legacy/SOURCES.md)和[Office 与 OFD](../testdata/office/SOURCES.md)。

[逐份打印记录](office-audit.md)列出六种格式的页数、文字统计和重点核对项。复核图片页时检查渲染结果。跨页图表可能包含被裁剪区隐藏的文字，提取文字不足以判断可见范围。

在 CUPS Web 中执行 `make all` 后，运行 `make test-office-print`。测试将每份样本交给转换接口和定时打印任务，逐页比较接口返回的 PDF 和本地模拟 IPP 打印机收到的 PDF。无需连接实体打印机。

## OpenDocument

[38 份 OpenDocument 样本对照结果](odf-audit.md)

三份 `testdata/office/sample.od*` 样本包含双语报告、公式合计及两页演示文稿。用 LibreOffice 导出参考 PDF 后，除页数外还要核对纸张尺寸、换行、字体和图表标签。运行 `go test ./internal/odf` 检查包结构、命名空间、样式、加密和资源限制，运行 `go test . -run 'Test(OD|OpenDocument|OpenFormula)'` 验证渲染、拼版与公式。

## DOCX 表格与截图回归

`sample_zh.docx` 的表格没有指定总宽度和布局方式。第一列宽 3000 twips，换算为 150 磅。测试直接测量 PDF 中“项目”和“说明”的起点间距。按单元格文字长短重新分配列宽时，这个距离曾缩小到 64.07 磅。

另在 [docx2pdf-go](https://github.com/hanxi/docx2pdf-go) 仓库运行以下命令。需要 Poppler 的 `pdfinfo`、`pdftotext` 和 `pdftoppm`。测试使用仓库中的固定字体，检查页数、内容和每页的截图。

```sh
GOLDEN=1 go test -count=1 -run '^TestGoldenSnapshots$' ./internal/verify
```

这组 142 个合成用例、194 页截图单独统计。跨页表格同时覆盖指定边框和省略边框的文档。

`132_table_header_at_top_of_page` 未指定字体。使用截图测试的 Liberation Sans 时，首行左侧文字折成 4 行，全表共 8 页。使用 CUPS Web 默认的 Noto Sans SC 时，首行左侧文字折成 5 行，原生 Go 和浏览器均输出 9 页。两种字体下的列宽都是 125 磅，每页从表头开始，80 行共 160 个单元格的正文均完整。

## 与独立参考 PDF 对照

使用原程序或已确认的参考工具导出 PDF。记录工具版本、系统字体、纸张、打印比例和打印范围。涉及字体的版式差异时，保留参考环境中的字体文件名或版本。外部样本保留来源及版本，没有再分发许可的文件只在本地使用。

参考文件名使用源文件全名加 `.pdf`。例如，`Word6_sections2.doc` 对应 `Word6_sections2.doc.pdf`。以下命令在 CUPS Web 根目录运行。

```sh
make docconvert-wasm
fixtures="$(go list -f '{{.Dir}}' github.com/hanxi/docconvert)/testdata"
go run github.com/hanxi/docconvert/cmd/check-parity \
  -worker frontend/public/docconvert-worker.js \
  -assets frontend/public/docconvert \
  -reference-dir /path/to/references \
  -render-dir /path/to/review \
  "$fixtures/legacy/Word6_sections2.doc"
```

- `-reference-dir` 报告页数、页框、规范化文字顺序和渲染差异，并按整份文档统计新增和缺失的非空白字符，便于识别重新分页时的文字移动。独立参考页框允许 0.01 pt 的舍入差。
- `-render-dir` 导出逐页参考图和 Go 输出图，例如 `page-0001-reference.png` 和 `page-0001-go.png`。页数不同时也会保存未配对的页。
- 已验收参考需要严格回归时，加上 `-require-reference-match`。页数、页框、文字或 72 DPI 像素超出匹配条件时，命令返回非零状态。

## 记录复测结果

记录源文件及版本、复现命令、docconvert 提交、Go 及参考工具版本、字体、受影响页码和预期结果。分别检查可见内容与文字提取。如果页数或文字顺序变化，用具体页面说明哪些内容发生移动，哪些内容实际缺失。涉及对照图时，注明绘图、字体、位置或分页上的具体差异。将仍可复现的问题更新到[格式兼容性与已知限制](format-compatibility.md)。
