# docconvert

[简体中文](README.md) · English · [Developer guide (Chinese)](AGENTS.md)

docconvert is a document conversion library for native Go and browser WebAssembly, used by [CUPS Web](https://github.com/hanxi/cups-web). It converts DOC, DOCX, XLS, XLSX, PPT, PPTX, ODT, ODS, ODP, OFD, text, and images to PDF. It also provides PDF repair, scaling, imposition, and watermarking.

Print regression covers 46 binary Office, 36 OOXML and three OpenDocument fixtures. Checks cover body text, numbering, pictures, Word table widths, wide worksheets, charts, slide masters and SmartArt. The [per-file print report](docs/en/office-audit.md) records reference differences and the scope of testing.

See [format compatibility and known limitations](docs/en/format-compatibility.md) and [conversion regression and reference PDFs](docs/en/conversion-regression.md).

## Use and build

Go 1.26.1 or later is required. To use the library, run `go get github.com/hanxi/docconvert` and import `github.com/hanxi/docconvert`.

For Office extension checks and OpenDocument password errors, import `github.com/hanxi/docconvert/format`. Use `format.IsOfficeFormat(".ODT")` and `errors.Is(err, format.ErrODFPassword)`. This package uses only the standard library and links no renderers or fonts. The existing root package API remains available.

Use `ScanPNGsToPDF` to embed scanned PNGs losslessly in order. Each page uses its own pixel dimensions and the scan DPI to determine its physical size. `ScanPNGToPDF` remains available for a single page.

Pass `-tags minimal_fonts` to both native and WASM builds to omit the optional Office and OFD font sets. Supply a regular TrueType face with the needed characters and use `WithOfficeFonts` for named DOCX and OpenDocument faces. The worker checks `cupsWebMinimalFonts` and mounts only the regular fallback. The default build retains the original font-specific layout and style regressions.

DOCX conversion uses `WithOfficeFonts` for named fonts. Use `WithDOCXGlyphFallback` to provide additional family names and a callback for up to 32 distinct missing characters. The renderer uses the same font data that passed glyph checks. Missing document families are reported separately.

```sh
go test ./...
GOOS=js GOARCH=wasm go build -o docconvert.wasm ./cmd/wasm
```

For browsers, use `wasm_exec.js` from the `lib/wasm/` directory of the Go toolchain used for the build. The `cmd/check-parity` tool compares native Go output with output from a browser worker. Pass the worker path with `-worker` and the directory containing the WASM, Go runtime, and fonts with `-assets`.

### OpenDocument

Pass `odt`, `ods` or `odp` to `OfficeConverter.Convert`. For encrypted files and presentation options use `ConvertWithOptions` and supply an `OfficeOptions` value with the format, original filename and per-request `ODFOptions`. `WithOfficeFonts` and `OfficeFontResolver` replace `WithDOCXFonts` and `DOCXFontResolver`. Rebuild the worker and native binary together.

Shared font utilities are now named `OfficeFontMetadata`, `OfficeFontStyle`, `OfficeFontSubstitute` and `MaxOfficeFontBytes`. For font discovery use `OfficeFontNames(ctx, data, options)`. The worker calls `cupsWebOfficeFontPlan(bytes, format, password?)` followed by `cupsWebRegisterOfficeFonts(local, bundled)`. See the [OpenDocument comparison](docs/en/odf-audit.md) for the tested files and remaining differences.

### Command line tool

`cmd/docconvert` is the command line tool published with each release. It reuses the same conversion API to turn DOC, DOCX, XLS, XLSX, PPT, PPTX, ODT, ODS, ODP, OFD, text, and images into PDF, and provides PDF tools for watermarks, scaling, repair, and manual duplex page order. It embeds no font: conversion uses a Chinese font installed on the system, or the font given with `-font`.

```sh
docconvert convert report.docx -o output/
docconvert watermark -text "Internal" input.pdf output.pdf
```

Download executables for Linux, macOS, and Windows from [Releases](https://github.com/hanxi/docconvert/releases), or run `go install github.com/hanxi/docconvert/cmd/docconvert@latest`. See the [command line tool guide](docs/en/cli.md) for details.

## License

This project uses the [MIT license](LICENSE). Third-party assets ship with their own licenses. [Office and OFD fixtures](testdata/office/SOURCES.md) · [Legacy Office fixtures](testdata/legacy/SOURCES.md) · [Test font license](testdata/fonts/NotoSansSC-OFL.txt) · [Office fallback font sources](assets/docx-fonts/SOURCES.md)
