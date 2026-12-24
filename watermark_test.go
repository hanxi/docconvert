package docconvert

import (
	"bytes"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/phpdave11/gofpdf"
)

func TestWatermarkPDFPreservesPageText(t *testing.T) {
	font, err := os.ReadFile("testdata/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	watermarkedPDF(t, font, &output)
	doc, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.Text, "Source text") || !strings.Contains(text.Text, "内部资料") {
		t.Errorf("PDF text did not retain the source and watermark: %q", text.Text)
	}
}

// A watermarked PDF must stay valid for strict pdfcpu passes such as scaling.
func TestWatermarkPDFStaysValidForStrictPasses(t *testing.T) {
	font, err := os.ReadFile("testdata/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	var watermarked, scaled bytes.Buffer
	watermarkedPDF(t, font, &watermarked)
	if err := ScalePDF(t.Context(), bytes.NewReader(watermarked.Bytes()), &scaled, 80); err != nil {
		t.Fatalf("scale a watermarked PDF: %v", err)
	}
	pages, err := PDFPageCount(t.Context(), bytes.NewReader(scaled.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if pages != 1 {
		t.Errorf("scaled watermarked PDF has %d pages, want 1", pages)
	}
}

func watermarkedPDF(t *testing.T, font []byte, output *bytes.Buffer) {
	t.Helper()
	source := gofpdf.New("P", "mm", "A4", "")
	source.AddPage()
	source.SetFont("Helvetica", "", 14)
	source.Text(20, 20, "Source text")
	source.Rect(20, 30, 25, 30, "D")
	var input bytes.Buffer
	if err := source.Output(&input); err != nil {
		t.Fatal(err)
	}
	if err := WatermarkPDF(t.Context(), bytes.NewReader(input.Bytes()), output, "内部资料", font); err != nil {
		t.Fatal(err)
	}
}
