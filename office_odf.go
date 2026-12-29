package docconvert

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/hanxi/docconvert/internal/odf"
)

// ODFOptions applies to one conversion. Do not retain document passwords
// on OfficeConverter, which may be shared by concurrent jobs.
type ODFOptions struct {
	Password            []byte
	IncludeHiddenSlides bool
	IncludeNotes        bool
}

func odfError(err error) error {
	switch {
	case errors.Is(err, odf.ErrInvalid):
		return fmt.Errorf("%w: %w", ErrInvalidOfficeDocument, err)
	case errors.Is(err, odf.ErrLimit):
		return ErrOfficeTooLarge
	default:
		return err
	}
}

// ErrODFPassword indicates a missing or incorrect OpenDocument password.
var ErrODFPassword = odf.ErrPassword

func (c *OfficeConverter) renderODF(ctx context.Context, files map[string]*zip.File, dst io.Writer, format, filename string, options ODFOptions, report *officeReport) error {
	d, err := openODF(ctx, files, format, options.Password)
	if err != nil {
		return err
	}
	d.Filename = filename
	d.IncludeHidden = options.IncludeHiddenSlides
	d.IncludeNotes = options.IncludeNotes
	l, err := c.newLayout(ctx, report.warnings)
	if err != nil {
		return err
	}
	if err := l.loadODFFonts(d, c.namedFonts); err != nil {
		return err
	}
	switch format {
	case "odt":
		err = l.renderODT(d)
	case "ods":
		err = l.renderODS(d)
	case "odp":
		err = l.renderODP(d)
	default:
		return ErrUnsupportedOffice
	}
	if err != nil {
		return err
	}
	return l.write(dst)
}

func openODF(ctx context.Context, files map[string]*zip.File, format string, password []byte) (*odf.Document, error) {
	return odf.Open(ctx, format, func(name string, limit int64) ([]byte, error) {
		f := files[name]
		if f == nil {
			return nil, fs.ErrNotExist
		}
		return readFile(ctx, f, limit)
	}, password)
}
