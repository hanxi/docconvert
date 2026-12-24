package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/hanxi/docconvert"
)

// pdfTool holds the parsed arguments of a tool that reads one PDF and writes
// one PDF. Output "-" writes to standard output.
type pdfTool struct {
	input, output string
	fontPath      string
}

func parsePDFTool(fs *flag.FlagSet, args []string) (pdfTool, error) {
	var tool pdfTool
	fs.StringVar(&tool.fontPath, "font", "", "TrueType font for CJK text (default: embedded Noto Sans SC)")
	if err := parseFlags(fs, args); err != nil {
		return tool, err
	}
	paths := fs.Args()
	if len(paths) != 2 {
		return tool, usageError("%s takes an input PDF and an output PDF", fs.Name())
	}
	tool.input, tool.output = paths[0], paths[1]
	if tool.input != "-" && tool.output != "-" && sameFile(tool.input, tool.output) {
		return tool, usageError("output %s would overwrite the input", tool.output)
	}
	return tool, nil
}

func watermarkCommand(args []string) error {
	fs := flag.NewFlagSet("watermark", flag.ContinueOnError)
	text := fs.String("text", "", "watermark text (required)")
	tool, err := parsePDFTool(fs, args)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*text) == "" {
		return usageError("watermark requires -text")
	}
	font, err := fallbackFont(tool.fontPath)
	if err != nil {
		return err
	}
	ctx, stop := commandContext()
	defer stop()
	return convertFile(tool.input, tool.output, func(src *os.File, _ int64, dst io.Writer) error {
		return docconvert.WatermarkPDF(ctx, src, dst, *text, font)
	})
}

func scaleCommand(args []string) error {
	fs := flag.NewFlagSet("scale", flag.ContinueOnError)
	percent := fs.Int("percent", 0, "scale of page content, 10 to 400 (required)")
	tool, err := parsePDFTool(fs, args)
	if err != nil {
		return err
	}
	if *percent < 10 || *percent > 400 {
		return usageError("-percent must be between 10 and 400")
	}
	ctx, stop := commandContext()
	defer stop()
	return convertFile(tool.input, tool.output, func(src *os.File, _ int64, dst io.Writer) error {
		return docconvert.ScalePDF(ctx, src, dst, *percent)
	})
}

func repairCommand(args []string) error {
	fs := flag.NewFlagSet("repair", flag.ContinueOnError)
	tool, err := parsePDFTool(fs, args)
	if err != nil {
		return err
	}
	font, err := fallbackFont(tool.fontPath)
	if err != nil {
		return err
	}
	ctx, stop := commandContext()
	defer stop()
	return convertFile(tool.input, tool.output, func(src *os.File, size int64, dst io.Writer) error {
		return docconvert.RepairPDFWithFontFallback(ctx, src, size, dst, font)
	})
}

func reverseEvenCommand(args []string) error {
	fs := flag.NewFlagSet("reverse-even", flag.ContinueOnError)
	paper := fs.String("paper", "A4", "paper size of a blank sheet: "+paperList)
	tool, err := parsePDFTool(fs, args)
	if err != nil {
		return err
	}
	width, height, err := paperSize(*paper)
	if err != nil {
		return fmt.Errorf("%w: %v", errUsage, err)
	}
	ctx, stop := commandContext()
	defer stop()
	return convertFile(tool.input, tool.output, func(src *os.File, _ int64, dst io.Writer) error {
		return docconvert.ReverseEvenPDF(ctx, src, dst, width, height)
	})
}
