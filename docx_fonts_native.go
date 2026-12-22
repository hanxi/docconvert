//go:build !js && !minimal_fonts

package docconvert

import (
	"embed"
	"sync"

	"github.com/hanxi/docconvert/internal/officefont"
)

//go:embed assets/docx-fonts/*/*.ttf
var documentFonts embed.FS

//go:embed assets/docx-fonts/NotoSansSC/Bold.ttf.gz
var notoSansSCBoldGzip []byte

var loadNotoSansSCBold = sync.OnceValue(func() []byte {
	return officefont.Unpack(notoSansSCBoldGzip)
})

func bundledDOCXFont(family, style string) []byte {
	if family == "NotoSansSC" && style == "Bold" {
		return loadNotoSansSCBold()
	}
	data, _ := documentFonts.ReadFile("assets/docx-fonts/" + family + "/" + style + ".ttf")
	return data
}
