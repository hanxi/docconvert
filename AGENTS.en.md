# docconvert developer guide

[简体中文](AGENTS.md) · English

## Project layout

- The root package provides document conversion and PDF processing APIs. Shared image-to-PDF code lives in `photopdf/`.
- `internal/` contains legacy Office parsers, drawing code, PDF character maps, and other internal implementations.
- `cmd/wasm/` is the browser entry point and calls the same Go APIs. `cmd/check-parity/` compares native Go output with output from a browser worker.
- `testdata/` contains regression fixtures, fonts, and source notes. Include source and license information with new third-party fixtures or fonts.

## Development and verification

- Use Go 1.26.1 or later. Format changed Go files with `gofmt` before committing.
- Run `go test ./...` and verify the browser build with `GOOS=js GOARCH=wasm go build -o docconvert.wasm ./cmd/wasm`.
- For conversion, layout, or PDF processing changes, run `make test-docconvert-parity` in [cups-web](https://github.com/hanxi/cups-web) with the same docconvert commit. This compares output from the production worker and native Go.
- Keep standalone tests and builds runnable from this repository. Supply the frontend worker and assets to `check-parity` as arguments when running integration checks.
- Update both languages when changing the README or developer guide.
