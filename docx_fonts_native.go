//go:build !js

package docconvert

import "embed"

//go:embed assets/docx-fonts/*/*.ttf
var documentFonts embed.FS

func bundledDOCXFont(family, style string) []byte {
	data, _ := documentFonts.ReadFile("assets/docx-fonts/" + family + "/" + style + ".ttf")
	return data
}
