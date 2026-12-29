package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"

	"github.com/go-fonts/dejavu/dejavusans"
	"github.com/hanxi/docconvert"
	"golang.org/x/image/font/sfnt"
)

// testFont is the repository's Noto Sans SC fixture. Tests pass it with
// -font so they do not depend on the fonts of the machine.
func testFont(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "testdata", "fonts", "NotoSansSC.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// withoutSystemFonts makes automatic font discovery find nothing.
func withoutSystemFonts(t *testing.T) {
	t.Helper()
	previous := fontCandidates
	fontCandidates = func() []string { return nil }
	t.Cleanup(func() { fontCandidates = previous })
}

func TestConvertDocumentsIntoDirectory(t *testing.T) {
	withoutSystemFonts(t)
	dir := t.TempDir()
	copyFixture(t, dir, "sample_zh.docx", "shading.ofd", "plain-text.txt", "ShrinkToFit.xlsx")
	output := filepath.Join(dir, "out") + string(filepath.Separator)
	if code := run([]string{"convert", "-font", testFont(t), "-o", output, "-q",
		filepath.Join(dir, "sample_zh.docx"), filepath.Join(dir, "shading.ofd"),
		filepath.Join(dir, "plain-text.txt"), filepath.Join(dir, "ShrinkToFit.xlsx")}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	for _, name := range []string{"sample_zh.pdf", "shading.pdf", "plain-text.pdf", "ShrinkToFit.pdf"} {
		assertPDF(t, filepath.Join(dir, "out", name), 1)
	}
}

func TestConvertWritesNextToInputByDefault(t *testing.T) {
	withoutSystemFonts(t)
	dir := t.TempDir()
	copyFixture(t, dir, "plain-text.txt")
	if code := run([]string{"convert", "-font", testFont(t), "-paper", "Letter", filepath.Join(dir, "plain-text.txt")}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	assertPDF(t, filepath.Join(dir, "plain-text.pdf"), 1)
}

func TestConvertPNGScansIntoOneDocument(t *testing.T) {
	withoutSystemFonts(t)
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
	withoutSystemFonts(t)
	dir := t.TempDir()
	writeJPEG(t, filepath.Join(dir, "photo.jpg"), 320, 200)
	if code := run([]string{"convert", filepath.Join(dir, "photo.jpg")}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	assertPDF(t, filepath.Join(dir, "photo.pdf"), 1)
}

func TestConvertUsageErrors(t *testing.T) {
	withoutSystemFonts(t)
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
	withoutSystemFonts(t)
	dir := t.TempDir()
	copyFixture(t, dir, "plain-text.txt")
	font := testFont(t)
	if code := run([]string{"convert", "-font", font, filepath.Join(dir, "plain-text.txt")}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	steps := []struct {
		name string
		args []string
	}{
		{"watermark", []string{"watermark", "-font", font, "-text", "内部资料", filepath.Join(dir, "plain-text.pdf"), filepath.Join(dir, "1-watermark.pdf")}},
		{"scale", []string{"scale", "-percent", "80", filepath.Join(dir, "1-watermark.pdf"), filepath.Join(dir, "2-scale.pdf")}},
		{"repair", []string{"repair", "-font", font, filepath.Join(dir, "2-scale.pdf"), filepath.Join(dir, "3-repair.pdf")}},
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
	withoutSystemFonts(t)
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
	withoutSystemFonts(t)
	dir := t.TempDir()
	copyFixture(t, dir, "plain-text.txt")
	output := filepath.Join(dir, "plain-text.pdf")
	if err := os.WriteFile(output, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"convert", "-font", testFont(t), filepath.Join(dir, "plain-text.txt"), "-o", output}); code != 0 {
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
	withoutSystemFonts(t)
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
	if code := run([]string{"convert", "-font", testFont(t), filepath.Join(dir, "plain-text.txt"), "-o", link}); code != 0 {
		t.Fatalf("convert exited with status %d", code)
	}
	if info, err := os.Lstat(link); err != nil {
		t.Fatal(err)
	} else if info.Mode()&os.ModeSymlink == 0 {
		t.Error("the symbolic link was replaced by a regular file")
	}
	assertPDF(t, target, 1)
}

// Commands that need a font must fail clearly when none is available.
func TestCommandsWithoutFontFail(t *testing.T) {
	withoutSystemFonts(t)
	dir := t.TempDir()
	copyFixture(t, dir, "plain-text.txt", "sample_zh.docx", "shading.ofd")
	writePNG(t, filepath.Join(dir, "scan.png"), 10, 10)
	writeJPEG(t, filepath.Join(dir, "photo.jpg"), 32, 20)
	if code := run([]string{"convert", filepath.Join(dir, "plain-text.txt"), "-o", filepath.Join(dir, "text.pdf")}); code != 1 {
		t.Errorf("convert text without a font exited with status %d, want 1", code)
	}
	if code := run([]string{"convert", filepath.Join(dir, "sample_zh.docx"), "-o", filepath.Join(dir, "docx.pdf")}); code != 1 {
		t.Errorf("convert docx without a font exited with status %d, want 1", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "docx.pdf")); !os.IsNotExist(err) {
		t.Error("a failed conversion left an output file")
	}
	if code := run([]string{"convert", filepath.Join(dir, "plain-text.txt"), "-font", filepath.Join(dir, "missing.ttf")}); code != 1 {
		t.Errorf("convert with a missing font exited with status %d, want 1", code)
	}
	notFont := filepath.Join(dir, "not-a-font.ttf")
	if err := os.WriteFile(notFont, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"convert", filepath.Join(dir, "plain-text.txt"), "-font", notFont}); code != 1 {
		t.Errorf("convert with an invalid font exited with status %d, want 1", code)
	}
	// OFD, PNG and JPEG do not need a font.
	for _, name := range []string{"shading.ofd", "scan.png", "photo.jpg"} {
		if code := run([]string{"convert", filepath.Join(dir, name), "-o", filepath.Join(dir, name+".pdf")}); code != 0 {
			t.Errorf("convert %s without a font exited with status %d, want 0", name, code)
		}
	}
	assertPDF(t, filepath.Join(dir, "shading.ofd.pdf"), 1)
}

func TestFontFromCollectionPrefersSimplifiedChinese(t *testing.T) {
	font, err := os.ReadFile(testFont(t))
	if err != nil {
		t.Fatal(err)
	}
	collection := buildCollection(t, renameFamily(font, "Noto Sans JP"), font)
	face, err := fontFromFile(collection, true)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sfnt.Parse(face)
	if err != nil {
		t.Fatal(err)
	}
	family, err := parsed.Name(nil, sfnt.NameIDFamily)
	if err != nil {
		t.Fatal(err)
	}
	if family != "Noto Sans SC" {
		t.Errorf("selected face %q, want Noto Sans SC", family)
	}
	if _, err := extractCollectionFace(collection, 2); err == nil {
		t.Error("extracting a face beyond the collection succeeded")
	}
	if _, err := fontFromFile([]byte("not a font"), false); err == nil {
		t.Error("a file that is not a font was accepted")
	}
	if _, err := fontFromFile(dejavusans.TTF, true); err == nil {
		t.Error("a font without Chinese glyphs was accepted as a system font")
	}
	if _, err := fontFromFile(dejavusans.TTF, false); err != nil {
		t.Errorf("an explicit Latin font was rejected: %v", err)
	}
}

func TestSystemFontSkipsUnusableCandidates(t *testing.T) {
	dir := t.TempDir()
	font, err := os.ReadFile(testFont(t))
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken.ttf")
	if err := os.WriteFile(broken, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	latin := filepath.Join(dir, "latin.ttf")
	if err := os.WriteFile(latin, dejavusans.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	collection := filepath.Join(dir, "cjk.ttc")
	if err := os.WriteFile(collection, buildCollection(t, font), 0o644); err != nil {
		t.Fatal(err)
	}
	previous := fontCandidates
	fontCandidates = func() []string {
		return []string{filepath.Join(dir, "missing.ttf"), broken, latin, collection, collection}
	}
	t.Cleanup(func() { fontCandidates = previous })
	resolved, source, err := systemFont()
	if err != nil {
		t.Fatal(err)
	}
	if source != collection {
		t.Errorf("used %s, want %s", source, collection)
	}
	if _, err := sfnt.Parse(resolved); err != nil {
		t.Errorf("resolved font does not parse: %v", err)
	}
	fontCandidates = func() []string { return []string{broken, latin} }
	if _, _, err := systemFont(); err == nil {
		t.Error("systemFont succeeded without a usable candidate")
	}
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

// buildCollection packs fonts into a font collection with one table
// directory per face.
func buildCollection(t *testing.T, fonts ...[]byte) []byte {
	t.Helper()
	type table struct {
		tag  [4]byte
		data []byte
	}
	faces := make([][]table, len(fonts))
	for i, font := range fonts {
		numTables := int(binary.BigEndian.Uint16(font[4:6]))
		for j := 0; j < numTables; j++ {
			record := font[12+16*j : 28+16*j]
			start := int(binary.BigEndian.Uint32(record[8:12]))
			length := int(binary.BigEndian.Uint32(record[12:16]))
			var tag [4]byte
			copy(tag[:], record[:4])
			faces[i] = append(faces[i], table{tag: tag, data: font[start : start+length]})
		}
	}
	dirLen := func(i int) int { return 12 + 16*len(faces[i]) }
	total := 12 + 4*len(fonts)
	for i := range faces {
		total += dirLen(i)
		for _, tb := range faces[i] {
			total += (len(tb.data) + 3) &^ 3
		}
	}
	out := make([]byte, total)
	copy(out[:4], "ttcf")
	binary.BigEndian.PutUint32(out[4:8], 0x00010000)
	binary.BigEndian.PutUint32(out[8:12], uint32(len(fonts)))
	position := 12 + 4*len(fonts)
	for i, face := range faces {
		binary.BigEndian.PutUint32(out[12+4*i:16+4*i], uint32(position))
		dir := out[position : position+dirLen(i)]
		copy(dir[:4], fonts[i][:4])
		binary.BigEndian.PutUint16(dir[4:6], uint16(len(face)))
		entrySelector := 0
		for 1<<(entrySelector+1) <= len(face) {
			entrySelector++
		}
		searchRange := 16 << entrySelector
		binary.BigEndian.PutUint16(dir[6:8], uint16(searchRange))
		binary.BigEndian.PutUint16(dir[8:10], uint16(entrySelector))
		binary.BigEndian.PutUint16(dir[10:12], uint16(16*len(face)-searchRange))
		position += dirLen(i)
	}
	for i, face := range faces {
		dirStart := int(binary.BigEndian.Uint32(out[12+4*i : 16+4*i]))
		for j, tb := range face {
			copy(out[position:], tb.data)
			record := out[dirStart+12+16*j : dirStart+28+16*j]
			copy(record[:4], tb.tag[:])
			binary.BigEndian.PutUint32(record[4:8], tableChecksum(tb.data))
			binary.BigEndian.PutUint32(record[8:12], uint32(position))
			binary.BigEndian.PutUint32(record[12:16], uint32(len(tb.data)))
			position += (len(tb.data) + 3) &^ 3
		}
	}
	return out
}

// renameFamily replaces the UTF-16BE family name in a font. The replacement
// must have the same length so table offsets stay valid.
func renameFamily(font []byte, family string) []byte {
	out := bytes.Clone(font)
	old := utf16BE("Noto Sans SC")
	if len(family) != len("Noto Sans SC") {
		return out
	}
	return bytes.ReplaceAll(out, old, utf16BE(family))
}

func utf16BE(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 0, 2*len(units))
	for _, unit := range units {
		out = binary.BigEndian.AppendUint16(out, unit)
	}
	return out
}

func TestOpenDocumentCLI(t *testing.T) {
	withoutSystemFonts(t)
	for format, pages := range map[string]int{"odt": 1, "ods": 1, "odp": 2} {
		t.Run(format, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "report.pdf")
			file := filepath.Join("..", "..", "testdata", "office", "sample."+format)
			if code := run([]string{"convert", "-font", testFont(t), "-o", output, file}); code != 0 {
				t.Fatalf("exit %d", code)
			}
			assertPDF(t, output, pages)
		})
	}
}
