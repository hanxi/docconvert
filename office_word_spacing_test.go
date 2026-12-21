package docconvert

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"strings"
	"testing"
	"unicode/utf16"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"github.com/hanxi/docconvert/internal/legacydoc"
	"golang.org/x/image/font/gofont/goregular"
)

func TestWordWrapKeepsLastWordWhenOnlySpaceOverflows(t *testing.T) {
	const line = "one two three"
	end, forced, err := fitOfficeLine(line, 7, 0, nil, func(int, string, rune, float64) (float64, error) {
		return 1, nil
	})
	if err != nil || forced || line[:end] != "one two" {
		t.Fatalf("got end=%d, forced=%v, error=%v", end, forced, err)
	}
}

func TestWord6SectionBodyKeepsHangingIndent(t *testing.T) {
	ctx := t.Context()
	source, err := os.ReadFile("testdata/legacy/Word6_sections2.doc")
	if err != nil {
		t.Fatal(err)
	}
	sections, err := legacydoc.Read(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range sections {
		for _, block := range section.Blocks {
			if !strings.HasPrefix(block.Text, "1\tThis statement of insolvency practice") {
				continue
			}
			if block.LeftIndent != 36 || block.FirstIndent != 0 || block.RightIndent != 0 {
				t.Fatalf("left, first and right indents are %.2f, %.2f, %.2f pt", block.LeftIndent, block.FirstIndent, block.RightIndent)
			}
			layout, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			lines, heights, err := layout.measureWordBodyLines(block, section.Width-section.Left-section.Right)
			if err != nil {
				t.Fatal(err)
			}
			if len(lines) < 2 || len(lines[0].fragments) < 3 || len(lines[1].fragments) < 2 {
				t.Fatalf("expected a numbered paragraph with a tab and a continuation, got %+v", lines)
			}
			first, next := lines[0].fragments, lines[1].fragments
			const single = 12 * 2355.0 / 2048 // Liberation Serif, including line gap.
			if math.Abs(heights[0]-single) > .01 || math.Abs(heights[1]-single) > .01 {
				t.Fatalf("expected %.2f pt line advances, got %v", single, heights)
			}
			if first[0].text != "1" || first[1].text != "" || math.Abs(first[0].advance+first[1].advance-36) > .01 ||
				next[0].text != "" || next[0].advance != 36 || !strings.HasPrefix(next[1].text, "the Society") {
				t.Fatalf("body and continuation should align at 36 pt: %+v, %+v", first, next)
			}
			return
		}
	}
	t.Fatal("missing introductory paragraph")
}

func TestConvertLegacyWordUsesDirectLineSpacing(t *testing.T) {
	t.Run("combined paragraph spacing", func(t *testing.T) {
		checkLegacyWordSpacing(t, false, 18, 20)
	})
	t.Run("separate paragraph spacing", func(t *testing.T) {
		checkLegacyWordSpacing(t, true, 24, 28)
	})
}

func checkLegacyWordSpacing(t *testing.T, separateSpacing bool, firstGap, secondGap float64) {
	t.Helper()
	ctx := t.Context()
	source := docWithWordLineSpacing(separateSpacing)
	var out bytes.Buffer
	if _, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(source), int64(len(source)), &out, "doc"); err != nil {
		t.Fatal(err)
	}
	doc, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	positions := make(map[string]float64)
	for _, item := range list.Items {
		if run, ok := item.(*displaylist.TextRun); ok {
			var line strings.Builder
			for _, glyph := range run.Glyphs {
				line.WriteString(glyph.Text)
			}
			positions[line.String()] = run.Bounds.Y0
		}
	}
	const single = 11 * 2384.0 / 2048 // DejaVu Sans line height at 11 pt.
	for _, test := range []struct {
		first, second string
		advance       float64
	}{
		{"Exact first", "Exact second", 20},
		{"Minimum first", "Minimum second", 19},
		{"Double first", "Double second", 2 * single},
		{"Single first", "Single second", single},
		{"Single second", "Gap first", single + firstGap},
		{"Gap first", "Gap second", single + secondGap},
	} {
		first, firstOK := positions[test.first]
		second, secondOK := positions[test.second]
		if !firstOK || !secondOK || math.Abs(second-first-test.advance) > .01 {
			t.Errorf("%q to %q: advance %g, want %g; found %v", test.first, test.second, second-first, test.advance, positions)
		}
	}
}

func TestLegacyWordKeepsParagraphsTogether(t *testing.T) {
	spacing := legacydoc.LineSpacing{Amount: -400, Set: true} // Exactly 20 points.
	for _, tc := range []struct {
		name   string
		blocks []legacydoc.Block
		want   [][]string
	}{
		{
			name: "keep with next",
			blocks: []legacydoc.Block{
				{Text: "Heading", KeepWithNext: true},
				{Text: "First body line"},
			},
			want: [][]string{{"Filler third"}, {"Heading", "First body line"}},
		},
		{
			name: "keep all lines",
			blocks: []legacydoc.Block{
				{Text: "First body line\nSecond body line", KeepLines: true},
			},
			want: [][]string{{"Filler third"}, {"First body line", "Second body line"}},
		},
		{
			name: "explicit page break",
			blocks: []legacydoc.Block{
				{Text: "Heading", KeepWithNext: true},
				{Text: "First body line", PageBreakBefore: true},
			},
			want: [][]string{{"Filler third", "Heading"}, {"First body line"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			blocks := append([]legacydoc.Block{{Text: "Filler first\nFiller second\nFiller third"}}, tc.blocks...)
			for i := range blocks {
				blocks[i].LineSpacing = spacing
			}
			sections := []legacydoc.Section{{
				Width: 200, Height: 120, Left: 15, Right: 15, Top: 15, Bottom: 15, Blocks: blocks,
			}}
			ctx := t.Context()
			layout, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := layout.renderLegacyWord(sections, 2); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := layout.write(&out); err != nil {
				t.Fatal(err)
			}
			document, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer document.Close()
			if document.NumPages() != len(tc.want) {
				t.Fatalf("pages = %d, want %d", document.NumPages(), len(tc.want))
			}
			for i, want := range tc.want {
				page, err := document.Page(i)
				if err != nil {
					t.Fatal(err)
				}
				content, err := page.Text(ctx)
				if err != nil {
					t.Fatal(err)
				}
				for _, line := range want {
					if !strings.Contains(content.Text, line) {
						t.Errorf("page %d missing %q in %q", i+1, line, content.Text)
					}
				}
			}
		})
	}
}

func docWithWordLineSpacing(separateSpacing bool) []byte {
	le := binary.LittleEndian
	word := make([]byte, 4096)
	le.PutUint16(word, 0xa5ec)
	le.PutUint16(word[2:], 0x0101)
	const exact = "Exact first\vExact second\r"
	const minimum = "Minimum first\vMinimum second\r"
	const double = "Double first\vDouble second\r"
	const single = "Single first\vSingle second\r"
	const gapOne = "Gap first\r"
	const gapTwo = "Gap second\r"
	text := utf16.Encode([]rune(exact + minimum + double + single + gapOne + gapTwo))
	le.PutUint32(word[0x4c:], uint32(len(text)))
	const fcText = 0x800
	for i, ch := range text {
		le.PutUint16(word[fcText+2*i:], ch)
	}

	clx := []byte{2, 16, 0, 0, 0}
	clx = append(clx, noteFixturePositions(0, len(text))...)
	clx = append(clx, 0, 0, 0, 8, 0, 0, 0, 0)
	le.PutUint32(word[0x1a6:], uint32(len(clx)))
	const fkpPage = 6
	papxTable := noteFixturePositions(fcText, fcText+2*len(text), fkpPage)
	le.PutUint32(word[0x102:], uint32(len(clx)))
	le.PutUint32(word[0x106:], uint32(len(papxTable)))
	fkp := word[fkpPage*512 : (fkpPage+1)*512]
	boundaries := []int{0, len(exact), len(exact + minimum), len(exact + minimum + double),
		len(exact + minimum + double + single), len(text) - len(gapTwo), len(text)}
	for i, cp := range boundaries {
		le.PutUint32(fkp[4*i:], uint32(fcText+2*cp))
	}
	count := len(boundaries) - 1
	fkp[511] = byte(count)
	for i, setting := range []struct {
		amount                  int16
		multiple, before, after uint16
	}{{amount: -400}, {amount: 380}, {amount: 480, multiple: 1}, {after: 120}, {before: 360, after: 400}, {before: 160}} {
		props := []byte{0, 0} // Paragraph style index.
		if setting.amount != 0 {
			props = le.AppendUint16(props, 0x6412)
			props = le.AppendUint16(props, uint16(setting.amount))
			props = le.AppendUint16(props, setting.multiple)
		}
		if setting.before != 0 {
			props = le.AppendUint16(props, 0xa413)
			props = le.AppendUint16(props, setting.before)
		}
		if setting.after != 0 {
			props = le.AppendUint16(props, 0xa414)
			props = le.AppendUint16(props, setting.after)
		}
		offset := 350 + 24*i
		fkp[4*len(boundaries)+13*i] = byte(offset / 2)
		fkp[offset+1] = byte(len(props) / 2)
		copy(fkp[offset+2:], props)
	}
	table := append(clx, papxTable...)
	le.PutUint32(word[0xa2:], uint32(len(table)))
	le.PutUint32(word[0xa6:], 18)
	styles := make([]byte, 18)
	le.PutUint16(styles, 16) // Stshif, whose default ASCII font index is zero.
	le.PutUint16(styles[4:], 10)
	table = append(table, styles...)
	le.PutUint32(word[0x112:], uint32(len(table)))
	fontTable := []byte{1, 0, 0, 0} // One FFN, no extra data.
	font := make([]byte, 40)
	for _, unit := range utf16.Encode([]rune("Arial Narrow\x00")) {
		font = le.AppendUint16(font, unit)
	}
	font[0] = byte(len(font) - 1)
	fontTable = append(fontTable, font...)
	le.PutUint32(word[0x116:], uint32(len(fontTable)))
	table = append(table, fontTable...)
	dop := make([]byte, 544) // Dop2000, whose Copts records the paragraph spacing mode.
	if separateSpacing {
		dop[512] = 4
	}
	le.PutUint32(word[0x192:], uint32(len(table)))
	le.PutUint32(word[0x196:], uint32(len(dop)))
	table = append(table, dop...)
	return cfbtest.Build([]cfbtest.Entry{
		{Path: []string{"WORDDOCUMENT"}, Data: word},
		{Path: []string{"0table"}, Data: table},
	})
}
