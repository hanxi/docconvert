package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/hanxi/docconvert"
)

func TestConvertDocumentsIntoDirectory(t *testing.T) {
	dir := t.TempDir()
	copyFixture(t, dir, "sample_zh.docx", "shading.ofd", "plain-text.txt", "ShrinkToFit.xlsx")
	output := filepath.Join(dir, "out") + string(filepath.Separator)
	if code := run([]string{"convert", "-o", output, "-q",
		filepath.Join(dir, "sample_zh.docx"), filepath.Join(dir, "shading.ofd"),
		filepath.Join(dir, "plain-text.txt"), filepath.Join(dir, "ShrinkToFit.xlsx")}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	for _, name := range []string{"sample_zh.pdf", "shading.pdf", "plain-text.pdf", "ShrinkToFit.pdf"} {
		assertPDF(t, filepath.Join(dir, "out", name), 1)
	}
}

func TestConvertWritesNextToInputByDefault(t *testing.T) {
	dir := t.TempDir()
	copyFixture(t, dir, "plain-text.txt")
	if code := run([]string{"convert", filepath.Join(dir, "plain-text.txt"), "-paper", "Letter"}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	assertPDF(t, filepath.Join(dir, "plain-text.pdf"), 1)
}

func TestConvertPNGScansIntoOneDocument(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "a.png"), 2480, 3508)
	writePNG(t, filepath.Join(dir, "b.png"), 100, 50)
	output := filepath.Join(dir, "scans.pdf")
	if code := run([]string{"convert", filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png"), "-o", output}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	assertPDF(t, output, 2)
}

func TestConvertJPEG(t *testing.T) {
	dir := t.TempDir()
	writeJPEG(t, filepath.Join(dir, "photo.jpg"), 320, 200)
	if code := run([]string{"convert", filepath.Join(dir, "photo.jpg")}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	assertPDF(t, filepath.Join(dir, "photo.pdf"), 1)
}

func TestConvertUsageErrors(t *testing.T) {
	dir := t.TempDir()
	copyFixture(t, dir, "plain-text.txt", "sample_zh.docx")
	text := filepath.Join(dir, "plain-text.txt")
	docx := filepath.Join(dir, "sample_zh.docx")
	pdf := filepath.Join(dir, "plain-text.pdf")
	// A second input with the same base name collides on the output name.
	twin := filepath.Join(dir, "plain-text.ofd")
	if data, err := os.ReadFile(text); err != nil {
		t.Fatal(err)
	} else if err := os.WriteFile(twin, data, 0o644); err != nil {
		t.Fatal(err)
	}
	writePNG(t, filepath.Join(dir, "scan.png"), 10, 10)
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"no input", []string{"convert"}, 2},
		{"unsupported extension", []string{"convert", pdf}, 2},
		{"missing input", []string{"convert", filepath.Join(dir, "missing.docx")}, 1},
		{"several inputs to one file", []string{"convert", "-o", pdf, text, docx}, 2},
		{"output overwrites input", []string{"convert", "-o", text, text}, 2},
		{"two inputs share an output", []string{"convert", text, twin, "-o", filepath.Join(dir, "out") + string(filepath.Separator)}, 2},
		{"tool output overwrites input", []string{"repair", pdf, pdf}, 2},
		{"scan mixed with document", []string{"convert", filepath.Join(dir, "scan.png"), docx}, 2},
		{"unknown paper", []string{"convert", "-paper", "A6", text}, 2},
		{"scale percent too small", []string{"scale", "-percent", "5", pdf, pdf + ".out"}, 2},
		{"watermark without text", []string{"watermark", pdf, pdf + ".out"}, 2},
		{"tool with one path", []string{"repair", pdf}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if code := run(tc.args); code != tc.want {
				t.Errorf("run(%q) exited with status %d, want %d", tc.args, code, tc.want)
			}
		})
	}
	if code := run(nil); code != 2 {
		t.Errorf("run without a command exited with status %d, want 2", code)
	}
	if code := run([]string{"unknown"}); code != 2 {
		t.Errorf("unknown command exited with status %d, want 2", code)
	}
}

func TestPDFToolsChain(t *testing.T) {
	dir := t.TempDir()
	copyFixture(t, dir, "plain-text.txt")
	source := filepath.Join(dir, "plain-text.txt")
	if code := run([]string{"convert", source}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	pages := []string{filepath.Join(dir, "plain-text.pdf")}
	steps := []struct {
		name string
		args []string
	}{
		{"watermark", []string{"watermark", "-text", "内部资料", pages[0], filepath.Join(dir, "1-watermark.pdf")}},
		{"scale", []string{"scale", "-percent", "80", filepath.Join(dir, "1-watermark.pdf"), filepath.Join(dir, "2-scale.pdf")}},
		{"repair", []string{"repair", filepath.Join(dir, "2-scale.pdf"), filepath.Join(dir, "3-repair.pdf")}},
		{"reverse-even", []string{"reverse-even", filepath.Join(dir, "3-repair.pdf"), filepath.Join(dir, "4-reverse.pdf")}},
	}
	for _, step := range steps {
		if code := run(step.args); code != 0 {
			t.Fatalf("%s exited with status %d", step.name, code)
		}
		assertPDF(t, step.args[len(step.args)-1], 1)
	}
}

func TestReverseEvenKeepsHalfOfThePages(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "a.png"), 10, 10)
	output := filepath.Join(dir, "scans.pdf")
	if code := run([]string{"convert", filepath.Join(dir, "a.png"), "-dpi", "10", "-o", output}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	reversed := filepath.Join(dir, "reversed.pdf")
	if code := run([]string{"reverse-even", "-paper", "A5", output, reversed}); code != 0 {
		t.Fatalf("reverse-even exited with status %d", code)
	}
	// One page becomes a blank sheet back for the odd page count.
	assertPDF(t, reversed, 1)
}

func TestConvertKeepsExistingOutputPermissions(t *testing.T) {
	dir := t.TempDir()
	copyFixture(t, dir, "plain-text.txt")
	output := filepath.Join(dir, "plain-text.pdf")
	if err := os.WriteFile(output, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"convert", filepath.Join(dir, "plain-text.txt"), "-o", output}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	info, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("output permissions are %o, want 600", perm)
	}
	assertPDF(t, output, 1)
}

func TestConvertWritesThroughSymbolicLink(t *testing.T) {
	dir := t.TempDir()
	copyFixture(t, dir, "plain-text.txt")
	target := filepath.Join(dir, "real.pdf")
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.pdf")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symbolic links are unavailable: %v", err)
	}
	if code := run([]string{"convert", filepath.Join(dir, "plain-text.txt"), "-o", link}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	if info, err := os.Lstat(link); err != nil {
		t.Fatal(err)
	} else if info.Mode()&os.ModeSymlink == 0 {
		t.Error("the symbolic link was replaced by a regular file")
	}
	assertPDF(t, target, 1)
}

func TestVersionAndHelp(t *testing.T) {
	if code := run([]string{"version"}); code != 0 {
		t.Errorf("version exited with status %d", code)
	}
	if code := run([]string{"--help"}); code != 0 {
		t.Errorf("help exited with status %d", code)
	}
	if code := run([]string{"convert", "-h"}); code != 0 {
		t.Errorf("convert -h exited with status %d", code)
	}
}

// assertPDF checks that path is a PDF with at least min pages.
func assertPDF(t *testing.T, path string, min int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("%s does not start with a PDF header", path)
	}
	pages, err := docconvert.PDFPageCount(context.Background(), bytes.NewReader(data))
	if err != nil {
		t.Fatalf("count pages of %s: %v", path, err)
	}
	if pages < min {
		t.Errorf("%s has %d pages, want at least %d", path, pages, min)
	}
}

func copyFixture(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "office", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func writePNG(t *testing.T, path string, width, height int) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, gradient(width, height)); err != nil {
		t.Fatal(err)
	}
}

func writeJPEG(t *testing.T, path string, width, height int) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := jpeg.Encode(file, gradient(width, height), &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
}

func gradient(width, height int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	return img
}
