package legacydoc

import (
	"encoding/binary"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestWordParagraphFontSizeFromCharacterRuns(t *testing.T) {
	text := []rune("Title\rBody\rMixed\r")
	const first = 64
	stream := make([]byte, 2*fkpSize)
	fkp := stream[fkpSize:]
	le := binary.LittleEndian
	// The first two paragraphs each use a single size. The last has two
	// character runs with different sizes.
	for i, cp := range []uint32{0, 6, 11, 13, 17} {
		le.PutUint32(fkp[4*i:], first+cp)
	}
	fkp[fkpSize-1] = 4
	for i, size := range []uint16{36, 28, 24, 22} {
		offset := 100 + 6*i
		fkp[20+i] = byte(offset)
		fkp[2*offset] = 8 // Two CHPX properties.
		le.PutUint16(fkp[2*offset+1:], 0x4a43)
		le.PutUint16(fkp[2*offset+3:], size)
		le.PutUint16(fkp[2*offset+5:], 0x4a4f)
		le.PutUint16(fkp[2*offset+7:], uint16(i%2))
	}
	bte := le.AppendUint32(nil, first)
	bte = le.AppendUint32(bte, first+uint32(len(text)))
	bte = le.AppendUint32(bte, 1)
	doc := document{stream: stream, text: text, bteChpx: bte,
		fontNames: []string{"Arial Narrow", "Courier New"},
		pieces:    []piece{{cpEnd: len(text), fc: first, compressed: true}}}
	blocks, err := doc.paragraphs(t.Context(), 0, len(text), false, false)
	if err != nil {
		t.Fatal(err)
	}
	var got []float64
	for _, block := range blocks {
		got = append(got, block.FontSize)
	}
	if want := []float64{18, 14, 0}; !slices.Equal(got, want) {
		t.Fatalf("font sizes = %v, want %v", got, want)
	}
	if want := []FontSizeRun{{End: 5, Size: 18, Face: DejaVuSans}}; !slices.Equal(blocks[0].FontSizes, want) {
		t.Fatalf("Title runs = %v, want %v", blocks[0].FontSizes, want)
	}
	if want := []FontSizeRun{{End: 2, Size: 12, Face: DejaVuSans}, {End: 5, Size: 11, Face: LiberationMono}}; !slices.Equal(blocks[2].FontSizes, want) {
		t.Fatalf("mixed runs = %v, want %v", blocks[2].FontSizes, want)
	}
	if got, want := blocks[0].SingleLineHeightScale, 2384.0/2048; got != want {
		t.Errorf("Title scale = %g, want %g", got, want)
	}
	if got, want := blocks[1].SingleLineHeightScale, 2320.0/2048; got != want {
		t.Errorf("Body scale = %g, want %g", got, want)
	}
	if got := blocks[2].SingleLineHeightScale; got != 0 {
		t.Errorf("Mixed paragraph scale = %g, want fallback", got)
	}
	blocks[2].LineSpacing = LineSpacing{Amount: 360, Multiple: true, Set: true}
	if got := blocks[2].LineHeight(12, 1.2); got != 18 {
		t.Errorf("Mixed paragraph multiple = %g, want fallback of 18 pt", got)
	}
}

func TestWord97CharacterStyleToggleAndClears(t *testing.T) {
	// The paragraph is italic, underlined and highlighted. A character
	// style toggles bold and explicitly clears the inherited underline.
	base := scanWordCharacterProperties([]byte{0x36, 8, 1, 0x3e, 0x2a, 1, 0x0c, 0x2a, 7}, nil, wordCharacterProperties{})
	style := scanWordCharacterProperties([]byte{0x35, 8, 0x81, 0x3e, 0x2a, 0}, nil, wordCharacterProperties{})
	styles := []wordStyle{{kind: wordCharacterStyle, wordCharacterProperties: style}}
	group := []byte{0x30, 0x4a, 0, 0, 0x37, 8, 0x81, 0x40, 0x88, 0xf6, 0xff, 0x48, 0x2a, 1}
	ch := scanWordCharacterProperties(group, styles, base)
	if ch.emphasis != charBold|charItalic|charStrike || ch.spacingTwips != -10 || ch.script != 1 ||
		ch.highlight.R != 255 || ch.highlight.G != 255 || ch.highlight.B != 0 || ch.highlight.A != 255 {
		t.Fatalf("incorrect inherited character formatting %+v", ch)
	}
	reset := scanWordCharacterProperties(append(slices.Clone(group), 0x35, 8, 0x81, 0x0c, 0x2a, 0), styles, base)
	if reset.emphasis != charItalic|charStrike || reset.highlight.A != 0 {
		t.Fatalf("override %+v", reset)
	}
	plain := scanWordCharacterProperties(append(slices.Clone(group), 0x33, 0x2a, 0), styles, base)
	if plain != base {
		t.Fatalf("plain failed to restore the paragraph style %+v", plain)
	}
}

func TestWordCharacterBorders(t *testing.T) {
	base := scanWordCharacterProperties([]byte{0x65, 0x68, 1, 1, 6, 31}, nil, wordCharacterProperties{})
	if !base.hasBorder || base.border != (TextBorder{Style: 1, Width: 2, Color: wordTextPalette(6)}) {
		t.Fatalf("Brc80 border %+v", base.border)
	}
	// A later Brc replaces the palette entry with an RGB color.
	group := []byte{0x72, 0xca, 8, 20, 40, 60, 0, 4, 3, 0, 0}
	ch := scanWordCharacterProperties(group, nil, base)
	if c := ch.border.Color; ch.border.Style != 3 || ch.border.Width != 4 || c.R != 20 || c.G != 40 || c.B != 60 {
		t.Fatalf("Brc border %+v", ch.border)
	}
	if got := scanWordCharacterProperties(group[:10], nil, base); got != base {
		t.Errorf("truncated border overwrote the style: %+v", got)
	}
	cleared := scanWordCharacterProperties([]byte{0x65, 0x68, 0, 0, 0, 0}, nil, wordCharacterProperties{})
	if got := base.withStyle(cleared); !got.hasBorder || got.border != (TextBorder{}) {
		t.Errorf("character style did not clear inherited border: %+v", got)
	}
}

func TestWordListIndentAndContextualSpacing(t *testing.T) {
	data, err := os.ReadFile("../../testdata/legacy/Lists.doc")
	if err != nil {
		t.Fatal(err)
	}
	names := FontNames(data)
	if !slices.Contains(names, "Calibri") || !slices.Contains(names, "Cambria") {
		t.Fatalf("font table %v", names)
	}
	sections, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][3]float64{
		"Unordered list 1": {36, 18, 0}, "UL 3": {36, 18, 10},
		"ML 5:1": {90, 72, 0}, "ML 2:4": {36, 18, 0},
		"Indented once": {36, 36, 10}, "Indented twice": {72, 72, 10}, "Indented three times": {108, 108, 10},
	}
	for _, p := range sections[0].Blocks {
		text := p.Text
		if _, after, found := strings.Cut(text, "\t"); found {
			text = after
		}
		if expected, ok := want[text]; ok {
			if got := [3]float64{p.LeftIndent, p.FirstIndent, p.AfterSpacing}; got != expected {
				t.Errorf("%s: got %v, want %v", text, got, expected)
			}
			delete(want, text)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing paragraphs %v", want)
	}
}

func TestWordTextEffectsFollowStyleToggles(t *testing.T) {
	base := scanWordCharacterProperties([]byte{0x38, 8, 1, 0x39, 8, 1}, nil, wordCharacterProperties{})
	if base.emphasis != charOutline|charShadow {
		t.Fatalf("outline and shadow flags = %x", base.emphasis)
	}
	if early := scanWord6CharacterProperties([]byte{88, 1, 89, 1}, wordCharacterProperties{}); early != base {
		t.Errorf("Word 6 and Word 97 disagree on outline and shadow: %v, %v", early, base)
	}
	for _, tc := range []struct {
		code byte
		want uint16
	}{{0x54, charImprint}, {0x58, charEmboss}} {
		effect := scanWordCharacterProperties([]byte{0x38, 8, 0x81, 0x39, 8, 0, tc.code, 8, 1}, nil, base)
		if effect.emphasis != tc.want {
			t.Errorf("effect %x = %x, expected %x", tc.code, effect.emphasis, tc.want)
		}
		if reset := scanWordCharacterProperties([]byte{tc.code, 8, 0x81}, nil, effect); reset.emphasis != 0 {
			t.Errorf("effect %x was not toggled off", tc.code)
		}
	}
}
