# docconvert

[简体中文](README.md) · English · [Developer guide (Chinese)](AGENTS.md)

docconvert is a document conversion library for native Go and browser WebAssembly, used by [CUPS Web](https://github.com/hanxi/cups-web). It converts DOC, DOCX, XLS, XLSX, PPT, PPTX, OFD, text, and images to PDF. It also provides PDF repair, scaling, imposition, and watermarking.

Print regression covers 46 legacy and 36 modern Office fixtures, including Chinese in all six formats. Checks cover body text, numbering, pictures, Word table widths, wide worksheets, charts, slide masters and SmartArt. The [per-file print report](docs/en/office-audit.md) records reference differences and the scope of testing.

See [format compatibility and known limitations](docs/en/format-compatibility.md) and [conversion regression and reference PDFs](docs/en/conversion-regression.md).

## Use and build

Go 1.26.1 or later is required. To use the library, run `go get github.com/hanxi/docconvert` and import `github.com/hanxi/docconvert`.

Use `ScanPNGsToPDF` to embed scanned PNGs losslessly in order. Each page uses its own pixel dimensions and the scan DPI to determine its physical size. `ScanPNGToPDF` remains available for a single page.

Pass `-tags minimal_fonts` to both native and WASM builds to omit the optional Office and OFD font sets. Supply a regular TrueType face with the needed characters and use `WithDOCXFonts` for named DOCX faces. The worker checks `cupsWebMinimalFonts` and mounts only the regular fallback. The default build retains the original font-specific layout and style regressions.

```sh
go test ./...
GOOS=js GOARCH=wasm go build -o docconvert.wasm ./cmd/wasm
```

For browsers, use `wasm_exec.js` from the `lib/wasm/` directory of the Go toolchain used for the build. The `cmd/check-parity` tool compares native Go output with output from a browser worker. Pass the worker path with `-worker` and the directory containing the WASM, Go runtime, and fonts with `-assets`.

### Command line tool

`cmd/docconvert` is the command line tool published with each release. It reuses the same conversion API to turn DOC, DOCX, XLS, XLSX, PPT, PPTX, OFD, text, and images into PDF, and provides PDF tools for watermarks, scaling, repair, and manual duplex page order. It embeds Noto Sans SC as the Chinese fallback font and needs no setup.

```sh
docconvert convert report.docx -o output/
docconvert watermark -text "Internal" input.pdf output.pdf
```

Download executables for Linux, macOS, and Windows from [Releases](https://github.com/hanxi/docconvert/releases), or run `go install github.com/hanxi/docconvert/cmd/docconvert@latest`. See the [command line tool guide](docs/en/cli.md) for details.

## License

This project uses the [MIT license](LICENSE). Third-party assets ship with their own licenses. [Office and OFD fixtures](testdata/office/SOURCES.md) · [Legacy Office fixtures](testdata/legacy/SOURCES.md) · [Test font license](testdata/fonts/NotoSansSC-OFL.txt) · [Office fallback font sources](assets/docx-fonts/SOURCES.md) · [Command line tool font license](cmd/docconvert/fonts/NotoSansSC-OFL.txt)
