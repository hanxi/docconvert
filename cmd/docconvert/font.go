package main

import (
	_ "embed"
	"fmt"
	"os"

	"github.com/hanxi/docconvert/photopdf"
)

// The regular Noto Sans SC face and its OFL are the same files as
// testdata/fonts. It is the CJK fallback for Office, OFD, text and watermarks.
//
//go:embed fonts/NotoSansSC.ttf
var bundledFont []byte

const maxFontBytes = 24 << 20

// fallbackFont returns the TrueType font supplied by -font or the bundled one.
func fallbackFont(path string) ([]byte, error) {
	if path == "" {
		return bundledFont, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read font: %w", err)
	}
	if len(data) == 0 || len(data) > maxFontBytes {
		return nil, fmt.Errorf("font %s must be between 1 byte and 24 MiB", path)
	}
	return data, nil
}

// paperSize returns the page dimensions of a named paper in millimeters.
// Unknown names are rejected instead of silently falling back to A4.
func paperSize(name string) (float64, float64, error) {
	if _, ok := paperNames[name]; !ok {
		return 0, 0, fmt.Errorf("unknown paper %q, choose one of: %s", name, paperList)
	}
	_, size := photopdf.StandardPaper(name)
	return size.Wd, size.Ht, nil
}

var paperNames = map[string]bool{
	"A4": true, "A5": true, "A3": true, "A2": true, "A1": true,
	"Letter": true, "Legal": true, "5inch": true, "6inch": true, "7inch": true,
	"8inch": true, "10inch": true,
}

const paperList = "A4, A5, A3, A2, A1, Letter, Legal, 5inch, 6inch, 7inch, 8inch, 10inch"
