package docconvert

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func TestScanPNGToPDFUsesScanResolution(t *testing.T) {
	ctx := context.Background()
	scan := image.NewGray16(image.Rect(0, 0, 300, 600))
	scan.SetGray16(25, 50, color.Gray16{Y: 0x5823})
	var input, output bytes.Buffer
	if err := png.Encode(&input, scan); err != nil {
		t.Fatal(err)
	}
	if err := ScanPNGToPDF(ctx, bytes.NewReader(input.Bytes()), int64(input.Len()), &output, 300); err != nil {
		t.Fatal(err)
	}
	dimensions, err := api.PageDims(ctx, bytes.NewReader(output.Bytes()), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(dimensions) != 1 || math.Abs(dimensions[0].Width-72) > 0.01 || math.Abs(dimensions[0].Height-144) > 0.01 {
		t.Fatalf("page dimensions = %v, want one 72 × 144 pt page", dimensions)
	}
}

func TestScanPNGsPreservePageOrderAndSize(t *testing.T) {
	var scans []io.ReadSeeker
	for _, size := range []image.Point{{400, 200}, {200, 600}, {200, 200}} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewGray(image.Rectangle{Max: size})); err != nil {
			t.Fatal(err)
		}
		scans = append(scans, bytes.NewReader(buf.Bytes()))
	}
	var result bytes.Buffer
	ctx := context.Background()
	if err := ScanPNGsToPDF(ctx, scans, &result, 200); err != nil {
		t.Fatal(err)
	}
	dims, err := api.PageDims(ctx, bytes.NewReader(result.Bytes()), nil)
	if err != nil || len(dims) != len(scans) {
		t.Fatalf("scan dimensions %v, error %v", dims, err)
	}
	for i, want := range []image.Point{{144, 72}, {72, 216}, {72, 72}} {
		if dims[i].Width != float64(want.X) || dims[i].Height != float64(want.Y) {
			t.Errorf("page %d: got %v, want %v", i+1, dims[i], want)
		}
	}
	result.Reset()
	if err := ScanPNGsToPDF(ctx, append(scans, bytes.NewReader([]byte("corrupt"))), &result, 200); err == nil || result.Len() != 0 {
		t.Fatalf("invalid last page produced %d bytes, err=%v", result.Len(), err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := ScanPNGsToPDF(cancelled, scans, &result, 200); !errors.Is(err, context.Canceled) || result.Len() != 0 {
		t.Fatalf("cancelled scan produced %d bytes, err=%v", result.Len(), err)
	}
}
