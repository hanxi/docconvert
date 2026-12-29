package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/hanxi/docconvert"
)

type inputKind int

const (
	kindOffice inputKind = iota
	kindOFD
	kindText
	kindPNG
	kindJPEG
)

const supportedInputs = "doc docx xls xlsx ppt pptx odt ods odp ofd txt png jpg jpeg"

type input struct {
	path   string
	kind   inputKind
	format string
}

type convertOptions struct {
	ctx           context.Context
	font          []byte
	width, height float64
	dpi           int
	quiet         bool
	converter     *docconvert.OfficeConverter
	odf           docconvert.ODFOptions
}

// job is one output PDF. Only PNG scans share an output.
type job struct {
	inputs []input
	output string
}

func convertCommand(args []string) error {
	fs := flag.NewFlagSet("convert", flag.ContinueOnError)
	output := fs.String("o", "", "output PDF file or existing directory")
	fontPath := fs.String("font", "", "TrueType font for Chinese fallback (default: the first usable system font)")
	paper := fs.String("paper", "A4", "paper size for text files: "+paperList)
	dpi := fs.Int("dpi", 300, "resolution that sets the page size of PNG files")
	passwordStdin := fs.Bool("password-stdin", false, "read an OpenDocument password from standard input")
	notes := fs.Bool("notes", false, "include ODP speaker notes")
	hidden := fs.Bool("hidden-slides", false, "include hidden ODP slides")
	quiet := fs.Bool("q", false, "do not print layout warnings")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	paths := fs.Args()
	if len(paths) == 0 {
		return usageError("convert requires at least one input file")
	}
	if *dpi < 1 || *dpi > 2400 {
		return usageError("-dpi must be between 1 and 2400")
	}
	width, height, err := paperSize(*paper)
	if err != nil {
		return fmt.Errorf("%w: %v", errUsage, err)
	}
	inputs := make([]input, 0, len(paths))
	for _, path := range paths {
		in, err := classifyInput(path)
		if err != nil {
			return err
		}
		inputs = append(inputs, in)
	}
	jobs, err := planJobs(inputs, *output)
	if err != nil {
		return err
	}

	// An interrupted conversion stops through the context so the partial
	// temporary file is removed.
	ctx, stop := commandContext()
	defer stop()
	opts := convertOptions{
		ctx:    ctx,
		width:  width,
		height: height,
		dpi:    *dpi,
		quiet:  *quiet,
	}
	opts.odf.IncludeHiddenSlides = *hidden
	opts.odf.IncludeNotes = *notes
	if *passwordStdin {
		data, err := io.ReadAll(io.LimitReader(os.Stdin, 4097))
		defer clear(data)
		if err != nil {
			return err
		}
		if len(data) > 4096 {
			return usageError("OpenDocument password exceeds input limit")
		}
		opts.odf.Password = bytes.TrimRight(data, "\r\n")
	}
	// Office and text conversion cannot run without a font. OFD, PNG and
	// JPEG inputs work without one unless -font asks for a specific font.
	needsFont := *fontPath != ""
	for _, job := range jobs {
		for _, in := range job.inputs {
			if in.kind == kindOffice || in.kind == kindText {
				needsFont = true
			}
		}
	}
	if needsFont {
		font, source, err := resolveFont(*fontPath)
		if err != nil {
			return err
		}
		if *fontPath == "" && !*quiet {
			fmt.Fprintf(os.Stderr, "docconvert: using system font %s\n", source)
		}
		opts.font = font
		opts.converter = docconvert.NewOfficeConverter(font, "")
	}
	for _, job := range jobs {
		if err := runJob(opts, job); err != nil {
			return fmt.Errorf("%s: %w", job.inputs[0].path, err)
		}
	}
	return nil
}

func classifyInput(path string) (input, error) {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	switch {
	case docconvert.IsOfficeFormat(ext):
		return input{path: path, kind: kindOffice, format: ext}, nil
	case ext == "ofd":
		return input{path: path, kind: kindOFD, format: ext}, nil
	case ext == "txt":
		return input{path: path, kind: kindText, format: ext}, nil
	case ext == "png":
		return input{path: path, kind: kindPNG, format: ext}, nil
	case ext == "jpg" || ext == "jpeg":
		return input{path: path, kind: kindJPEG, format: ext}, nil
	}
	return input{}, usageError("unsupported input %s (supported: %s)", path, supportedInputs)
}

// planJobs pairs every output with its inputs. Documents and JPEG files get
// one PDF each. PNG files are scanned into a single multi-page PDF, but only
// when no other kind of input is present.
func planJobs(inputs []input, output string) ([]job, error) {
	// A trailing separator names a directory that may not exist yet.
	if strings.HasSuffix(output, string(filepath.Separator)) {
		if err := os.MkdirAll(output, 0o755); err != nil {
			return nil, err
		}
	}
	if len(inputs) > 0 && inputs[0].kind == kindPNG {
		for _, in := range inputs {
			if in.kind != kindPNG {
				return nil, usageError("PNG scans cannot be mixed with other inputs: %s", in.path)
			}
		}
		target := output
		if info, err := os.Stat(target); output != "" && err == nil && info.IsDir() {
			target = filepath.Join(output, pdfName(inputs[0].path))
		}
		if target == "" {
			target = filepath.Join(filepath.Dir(inputs[0].path), pdfName(inputs[0].path))
		}
		if err := checkNotInput(target, inputs); err != nil {
			return nil, err
		}
		return []job{{inputs: inputs, output: target}}, nil
	}
	toDirectory := false
	if output != "" {
		info, err := os.Stat(output)
		if err == nil && info.IsDir() {
			toDirectory = true
		} else if len(inputs) > 1 {
			return nil, usageError("-o %s is a file but %d inputs were given", output, len(inputs))
		}
	}
	jobs := make([]job, 0, len(inputs))
	targets := make(map[string]bool, len(inputs))
	for _, in := range inputs {
		if in.kind == kindPNG {
			return nil, usageError("PNG scans cannot be mixed with other inputs: %s", in.path)
		}
		target := output
		switch {
		case toDirectory:
			target = filepath.Join(output, pdfName(in.path))
		case output == "":
			target = filepath.Join(filepath.Dir(in.path), pdfName(in.path))
		}
		if err := checkNotInput(target, inputs); err != nil {
			return nil, err
		}
		key := filepath.Clean(target)
		if targets[key] {
			return nil, usageError("several inputs would write the same output %s", target)
		}
		targets[key] = true
		jobs = append(jobs, job{inputs: []input{in}, output: target})
	}
	return jobs, nil
}

// pdfName names the PDF after the base name of path.
func pdfName(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base)) + ".pdf"
}

// checkNotInput refuses an output that would replace one of its inputs.
func checkNotInput(output string, inputs []input) error {
	for _, in := range inputs {
		if sameFile(output, in.path) {
			return usageError("output %s would overwrite the input %s", output, in.path)
		}
	}
	return nil
}

func sameFile(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	aInfo, aErr := os.Stat(a)
	bInfo, bErr := os.Stat(b)
	return aErr == nil && bErr == nil && os.SameFile(aInfo, bInfo)
}

func runJob(opts convertOptions, job job) error {
	if job.inputs[0].kind == kindPNG {
		return convertScans(opts, job)
	}
	in := job.inputs[0]
	switch in.kind {
	case kindOffice:
		return convertOffice(opts, in, job.output)
	case kindOFD:
		return convertFile(in.path, job.output, func(src *os.File, size int64, dst io.Writer) error {
			_, err := docconvert.ConvertOFDWithFallbackFont(opts.ctx, src, size, dst, opts.font)
			return err
		})
	case kindText:
		return convertFile(in.path, job.output, func(src *os.File, size int64, dst io.Writer) error {
			return docconvert.ConvertTextPDF(opts.ctx, io.NewSectionReader(src, 0, size), dst, opts.font, opts.width, opts.height)
		})
	case kindJPEG:
		return convertJPEG(opts.ctx, in.path, job.output)
	}
	return fmt.Errorf("unsupported input %s", in.path)
}

func convertOffice(opts convertOptions, in input, output string) error {
	return convertFile(in.path, output, func(src *os.File, size int64, dst io.Writer) error {
		warnings, missingFonts, err := opts.converter.ConvertWithOptions(opts.ctx, src, size, dst, docconvert.OfficeOptions{Format: in.format, Filename: filepath.Base(in.path), ODF: opts.odf})
		if err != nil {
			return err
		}
		for _, warning := range warnings {
			if warning == docconvert.OfficeMissingFonts {
				if !opts.quiet {
					fmt.Fprintf(os.Stderr, "docconvert: %s: document fonts not installed (%s); the PDF uses substitute faces\n",
						in.path, strings.Join(missingFonts, ", "))
				}
				continue
			}
			if warning == docconvert.OfficeLayoutChanged {
				if !opts.quiet {
					fmt.Fprintf(os.Stderr, "docconvert: %s: layout changed, review the PDF before printing\n", in.path)
				}
				continue
			}
			return fmt.Errorf("office conversion requires review: %s", warning)
		}
		return nil
	})
}

func convertScans(opts convertOptions, job job) error {
	scans := make([]io.ReadSeeker, 0, len(job.inputs))
	files := make([]*os.File, 0, len(job.inputs))
	defer func() {
		for _, file := range files {
			file.Close()
		}
	}()
	sizes := make([]int64, 0, len(job.inputs))
	for _, in := range job.inputs {
		file, err := os.Open(in.path)
		if err != nil {
			return err
		}
		files = append(files, file)
		info, err := file.Stat()
		if err != nil {
			return err
		}
		scans, sizes = append(scans, file), append(sizes, info.Size())
	}
	return writeOutput(job.output, func(dst io.Writer) error {
		if len(scans) == 1 {
			return docconvert.ScanPNGToPDF(opts.ctx, files[0], sizes[0], dst, opts.dpi)
		}
		return docconvert.ScanPNGsToPDF(opts.ctx, scans, dst, opts.dpi)
	})
}

// convertJPEG places a JPEG on a page sized to its pixels, as the library
// does for composed images. Unlike PNG scans it has no resolution metadata.
func convertJPEG(ctx context.Context, path, output string) error {
	return convertFile(path, output, func(src *os.File, size int64, dst io.Writer) error {
		const maxImage = 64 << 20
		if size < 1 || size > maxImage {
			return fmt.Errorf("image must be between 1 byte and 64 MiB, got %d bytes", size)
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(src, data); err != nil {
			return err
		}
		return docconvert.ComposeImagePDF(ctx, data, false, dst)
	})
}
