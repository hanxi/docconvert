# docconvert

简体中文 · [English](README.en.md) · [开发指南](AGENTS.md)

docconvert 是用于 Go 服务端和浏览器 WebAssembly 的文档转换库，由 [CUPS Web](https://github.com/hanxi/cups-web) 使用。它将 DOC、DOCX、XLS、XLSX、PPT、PPTX、ODT、ODS、ODP、OFD、文本和图像转换为 PDF，并提供 PDF 修复、缩放、拼版和水印功能。

打印回归包含 46 份二进制 Office、36 份 OOXML 和 3 份 OpenDocument 样本。测试核对正文和编号、图文混排、Word 表格列宽、宽表分页、图表、幻灯片母版及 SmartArt。查看[逐份打印记录](docs/office-audit.md)了解参考差异和验证范围。

参见[格式兼容性与已知限制](docs/format-compatibility.md)和[转换回归与参考 PDF](docs/conversion-regression.md)。

## 使用与构建

需要 Go 1.26.1 或更新版本。Go 项目可通过 `go get github.com/hanxi/docconvert` 添加依赖，并导入 `github.com/hanxi/docconvert`。

只需识别 Office 扩展名或判断 OpenDocument 密码错误时，导入仅依赖标准库的 `github.com/hanxi/docconvert/format`。使用 `format.IsOfficeFormat(".ODT")` 和 `errors.Is(err, format.ErrODFPassword)`，无需链接转换器或字体。根包原有的同名接口继续可用。

使用 `ScanPNGsToPDF` 将多张扫描 PNG 按顺序无损嵌入 PDF。每页按其像素尺寸和扫描 DPI 计算纸张大小。单页仍可调用 `ScanPNGToPDF`。

原生与 WASM 同时使用 `-tags minimal_fonts` 可移除 Office 与 OFD 的可选字体集。调用方需提供覆盖所需字符的常规 TrueType 字体，DOCX 与 OpenDocument 可通过 `WithOfficeFonts` 匹配指定字体。浏览器 worker 通过 `cupsWebMinimalFonts` 判断是否只挂载常规兜底字体。默认构建仍使用完整字体集，保留针对特定字形、字重和分页的回归基准。

DOCX 转换通过 `WithOfficeFonts` 获取文档指定的字体。`WithDOCXGlyphFallback` 可提供额外的候选字族及缺字回调。预检为缺失字符选择可用字形，渲染时复用同一份字体数据。回调最多报告 32 个不同字符，文档指定但不可用的字体仍单独报告。

```sh
go test ./...
GOOS=js GOARCH=wasm go build -o docconvert.wasm ./cmd/wasm
```

浏览器需要配套的 `wasm_exec.js`，请从用于构建的 Go 工具链的 `lib/wasm/` 目录获取。`cmd/check-parity` 可对照原生 Go 与实际浏览器 worker 的转换输出。运行时用 `-worker` 指定 worker，`-assets` 指定 WASM、Go 运行时和字体所在目录。

### OpenDocument

调用 `OfficeConverter.Convert` 时传入 `odt`、`ods` 或 `odp`。加密文档及演示文稿选项通过 `ConvertWithOptions` 传入，在 `OfficeOptions` 中指定格式、原始文件名及本次转换的 `ODFOptions`。迁移时将 `WithDOCXFonts` 和 `DOCXFontResolver` 改为 `WithOfficeFonts` 和 `OfficeFontResolver`，同步重建浏览器组件及原生程序。

共用字体工具现名为 `OfficeFontMetadata`、`OfficeFontStyle`、`OfficeFontSubstitute` 和 `MaxOfficeFontBytes`。使用 `OfficeFontNames(ctx, data, options)` 识别文档所需字体。浏览器统一调用 `cupsWebOfficeFontPlan(bytes, format, password?)` 和 `cupsWebRegisterOfficeFonts(local, bundled)`。测试文件和剩余差异见 [OpenDocument 打印结果对照](docs/odf-audit.md)。

### 命令行工具

`cmd/docconvert` 是随版本发布的命令行工具，复用同一套转换 API，把 DOC、DOCX、XLS、XLSX、PPT、PPTX、ODT、ODS、ODP、OFD、文本和图片转为 PDF，并提供水印、缩放、修复和手动双面反序等 PDF 工具。它不内嵌字体，转换时使用系统里的中文字体，也可以用 `-font` 指定。

```sh
docconvert convert 报告.docx -o 输出/
docconvert watermark -text "内部资料" 输入.pdf 输出.pdf
```

从 [Releases](https://github.com/hanxi/docconvert/releases) 下载 Linux、macOS 和 Windows 的可执行文件，或运行 `go install github.com/hanxi/docconvert/cmd/docconvert@latest`。完整用法见[命令行工具](docs/cli.md)。

## 许可

项目使用 [MIT 许可证](LICENSE)。第三方资产的许可证随文件提供。[Office 和 OFD 样本](testdata/office/SOURCES.md) · [旧版 Office 样本](testdata/legacy/SOURCES.md) · [测试字体许可证](testdata/fonts/NotoSansSC-OFL.txt) · [Office 替代字体来源](assets/docx-fonts/SOURCES.md)
