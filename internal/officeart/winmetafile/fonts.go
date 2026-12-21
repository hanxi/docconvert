package winmetafile

import (
	"errors"
	"strings"
	"sync"

	"codeberg.org/go-fonts/liberation/liberationmonobold"
	"codeberg.org/go-fonts/liberation/liberationmonobolditalic"
	"codeberg.org/go-fonts/liberation/liberationmonoitalic"
	"codeberg.org/go-fonts/liberation/liberationmonoregular"
	"codeberg.org/go-fonts/liberation/liberationsansbold"
	"codeberg.org/go-fonts/liberation/liberationsansbolditalic"
	"codeberg.org/go-fonts/liberation/liberationsansitalic"
	"codeberg.org/go-fonts/liberation/liberationsansregular"
	"codeberg.org/go-fonts/liberation/liberationserifbold"
	"codeberg.org/go-fonts/liberation/liberationserifbolditalic"
	"codeberg.org/go-fonts/liberation/liberationserifitalic"
	"codeberg.org/go-fonts/liberation/liberationserifregular"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/pdfw"
)

var ErrUnsupported = errors.New("Windows metafile uses artwork or glyphs the bundled renderer cannot represent")

type fontLoader func() *pdfw.FontFile

func loadFace(data []byte) fontLoader {
	return sync.OnceValue(func() *pdfw.FontFile {
		face, _ := canvas.FaceFile(data)
		return face
	})
}

var defaultFaces = [...]func() *pdfw.FontFile{
	loadFace(goregular.TTF), loadFace(gobold.TTF), loadFace(goitalic.TTF), loadFace(gobolditalic.TTF),
	loadFace(gomono.TTF), loadFace(gomonobold.TTF), loadFace(gomonoitalic.TTF), loadFace(gomonobolditalic.TTF),
}

// Keep text in Office metafiles close to its stored character advances.
// GDI positions may be clipped to individual spreadsheet cells.
var (
	sansFaces  = [...]fontLoader{loadFace(liberationsansregular.TTF), loadFace(liberationsansbold.TTF), loadFace(liberationsansitalic.TTF), loadFace(liberationsansbolditalic.TTF)}
	serifFaces = [...]fontLoader{loadFace(liberationserifregular.TTF), loadFace(liberationserifbold.TTF), loadFace(liberationserifitalic.TTF), loadFace(liberationserifbolditalic.TTF)}
	monoFaces  = [...]fontLoader{loadFace(liberationmonoregular.TTF), loadFace(liberationmonobold.TTF), loadFace(liberationmonoitalic.TTF), loadFace(liberationmonobolditalic.TTF)}
)

func (f fontSpec) face() *pdfw.FontFile {
	family := strings.ToLower(strings.TrimSpace(f.Family))
	variant := 0
	if f.bold() {
		variant |= 1
	}
	if f.Italic {
		variant |= 2
	}
	switch family {
	case "arial", "liberation sans":
		return sansFaces[variant]()
	case "times new roman", "liberation serif":
		return serifFaces[variant]()
	case "courier new", "liberation mono":
		return monoFaces[variant]()
	}
	if strings.Contains(family, "mono") || strings.Contains(family, "courier") || strings.Contains(family, "consol") {
		variant |= 4
	}
	return defaultFaces[variant]()
}
