# Conversion regression and reference PDFs

[简体中文](../conversion-regression.md) · English

## Native Go and WASM parity

Run `go test ./...` from the docconvert repository root to test local fixtures and conversion logic. From the CUPS Web root, use Go 1.26.1 and Node.js 22 to run the following target. The workflow uses the module version pinned in CUPS Web's `go.mod`.

```sh
make test-docconvert-parity
```

This target converts checked-in fixtures through the production worker. It compares page counts and checks dimensions, extractable text, and 72 DPI rendering page by page. It also verifies PDF watermarking, repair, and image-only output. See the [legacy Office](../../testdata/legacy/SOURCES.md) and [Office and OFD](../../testdata/office/SOURCES.md) fixture notices for sources and licenses.

The [per-file print report](office-audit.md) lists page counts, text statistics and checks for all six formats. Inspect rendered pages for graphics and clipped charts. Extracted text can include content outside the visible portion of a chart.

After a CUPS Web build with `make all`, run `make test-office-print` there. The conversion API and a scheduled print job use the same input. The test compares rendered PDF pages from the API and a local IPP test server. No physical printer is required.

## OpenDocument

[Results for 38 OpenDocument fixtures](odf-audit.md)

The three `testdata/office/sample.od*` files cover a bilingual report, a calculated total, and two slides. Compare page size, line breaks, fonts and chart labels against LibreOffice PDF exports. Matching page counts alone cannot establish visual fidelity. Run `go test ./internal/odf` for archive, namespace, style, encryption and resource checks. Run `go test . -run 'Test(OD|OpenDocument|OpenFormula)'` for rendering, composition and formula regressions.

## DOCX tables and snapshots

The table in `sample_zh.docx` omits the table width and layout mode. Its first column measures 3000 twips, or 150 pt. The test measures the distance between the starting positions of the two headers, 项目 and 说明, in the PDF. Redistributing the widths by text length previously reduced this distance to 64.07 pt.

Run the following command in [docx2pdf-go](https://github.com/hanxi/docx2pdf-go) with Poppler's `pdfinfo`, `pdftotext` and `pdftoppm` installed. The tests use the bundled test fonts to check pagination, text and the rendered image of every page.

```sh
GOLDEN=1 go test -count=1 -run '^TestGoldenSnapshots$' ./internal/verify
```

The 142 synthetic cases and 194 snapshots are counted separately from the Office corpus. Multi-page tables cover both explicit and omitted borders.

The `132_table_header_at_top_of_page` fixture leaves the font unspecified. With Liberation Sans in the snapshot suite, the first body cell wraps to four lines and the table spans eight pages. With the default Noto Sans SC in CUPS Web, the same cell wraps to five lines and both native Go and the browser produce nine pages. In both cases the two columns measure 125 pt each, every page starts with the header and all 160 body cells across 80 rows retain their full text.

## Comparing with independent reference PDFs

Export a PDF using the original application or an approved reference tool. Record the tool version, system fonts, paper, print scale, and print area. For font-sensitive layout differences, record the font filenames or versions used by the reference environment. Record the source and version of external samples. Keep files without redistribution permission local.

Name each reference by appending `.pdf` to the full input filename. For example, use `Word6_sections2.doc.pdf` for `Word6_sections2.doc`. Run these commands from the CUPS Web root.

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

- `-reference-dir` reports differences in page count, dimensions, normalized text order, and rendering. It counts missing and extra non-whitespace characters across the whole document to help identify text that moved during repagination. Independent reference page boxes allow 0.01 pt of rounding.
- `-render-dir` saves page images for the reference and Go output, such as `page-0001-reference.png` and `page-0001-go.png`. It also saves unmatched pages when page counts differ.
- Add `-require-reference-match` for strict regression checks against an approved reference. The command exits with a nonzero status if page count, dimensions, text, or 72 DPI pixels fail the comparison.

## Recording results

Record the source file and version, reproduction command, docconvert commit, Go and reference tool versions, fonts, affected pages, and expected output. Check visible content and extracted text separately. If pagination or text order changes, identify which content moved and which content is missing. Describe specific differences in artwork, fonts, placement, or pagination when including comparison images. Update reproducible issues in [Format compatibility and known limitations](format-compatibility.md).
