package docconvert

import (
	"bytes"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
)

// 中文物理题常用 ∼（U+223C）表示范围，Noto Sans SC 没有它的字形；没有
// 符号字体回退时应改写成全角波浪线而不是报缺字形。
func TestDOCXTildeOperatorFallsBackToWaveDash(t *testing.T) {
	font, err := os.ReadFile("testdata/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	source := minimalDOCXWithText(t, "在 t∼t 时间内")
	var output bytes.Buffer
	warnings, err := NewOfficeConverter(font, "").Convert(t.Context(), bytes.NewReader(source), int64(len(source)), &output, "docx")
	if err != nil {
		t.Fatal(err)
	}
	for _, warning := range warnings {
		if warning == OfficeMissingGlyphs {
			t.Fatalf("∼ should be replaced by a glyph the font has, got warnings %v", warnings)
		}
	}
	doc, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// 内置 DejaVu 符号字体时原字符可直接绘制，否则改写成全角波浪线。
	if !strings.Contains(text.Text, "t∼t") && !strings.Contains(text.Text, "t〜t") {
		t.Fatalf("expected searchable tilde or wave dash, got %q", text.Text)
	}
}
