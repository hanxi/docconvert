package docconvert

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// ScanPNGToPDF embeds a scanned PNG at its physical size without resampling it.
func ScanPNGToPDF(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, dpi int) error {
	if src == nil || size <= 0 || dpi <= 0 {
		return errors.New("scan image requires a positive input size and resolution")
	}
	return ScanPNGsToPDF(ctx, []io.ReadSeeker{io.NewSectionReader(src, 0, size)}, dst, dpi)
}

// ScanPNGsToPDF embeds one PNG per page in scan order. Each image starts at
// offset zero and determines its own physical page size at the supplied DPI.
// The caller retains ownership of the readers.
func ScanPNGsToPDF(ctx context.Context, scans []io.ReadSeeker, dst io.Writer, dpi int) error {
	if len(scans) == 0 || dpi <= 0 || dst == nil {
		return errors.New("scans require input, output and a positive resolution")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	opts := pdfcpu.DefaultImportConfig()
	opts.Pos, opts.DPI, opts.Scale, opts.ScaleAbs = types.Center, dpi, 1, true
	doc, err := pdfcpu.CreateContextWithXRefTable(model.NewStatelessConfiguration(), opts.PageDim)
	if err != nil {
		return err
	}
	parent, err := doc.Pages()
	if err != nil {
		return err
	}
	root, err := doc.DereferenceDict(*parent)
	if err != nil {
		return err
	}

	// A feeder may return different sizes or orientations within a single job.
	// ImportImages applies one shared media box, so add each page individually.
	for i, scan := range scans {
		if err := ctx.Err(); err != nil {
			return err
		}
		if scan == nil {
			return fmt.Errorf("scan page %d: missing input", i+1)
		}
		if _, err := scan.Seek(0, io.SeekStart); err != nil {
			return err
		}
		input := contextReader{ctx, scan}
		cfg, err := png.DecodeConfig(input)
		if err != nil {
			return fmt.Errorf("scan page %d: %w", i+1, err)
		}
		if _, err := scan.Seek(0, io.SeekStart); err != nil {
			return err
		}
		opts.PageDim = &types.Dim{
			Width:  float64(cfg.Width) * 72 / float64(dpi),
			Height: float64(cfg.Height) * 72 / float64(dpi),
		}
		refs, err := pdfcpu.NewPagesForImage(ctx, doc.XRefTable, input, parent, opts)
		if err != nil {
			return fmt.Errorf("scan page %d: %w", i+1, err)
		}
		if len(refs) != 1 {
			return fmt.Errorf("scan page %d: expected one image", i+1)
		}
		if err := doc.SetValid(*refs[0]); err != nil {
			return err
		}
		if err := model.AppendPageTree(refs[0], 1, root); err != nil {
			return err
		}
		doc.PageCount++
	}
	return api.WriteContext(ctx, doc, contextWriter{ctx, dst})
}

type contextReader struct {
	context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

type contextWriter struct {
	context.Context
	io.Writer
}

func (w contextWriter) Write(p []byte) (int, error) {
	if err := w.Err(); err != nil {
		return 0, err
	}
	return w.Writer.Write(p)
}
