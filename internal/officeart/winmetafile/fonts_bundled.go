//go:build !minimal_fonts

package winmetafile

import (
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
)

// Keep text in Office metafiles close to its stored character advances.
// GDI positions may be clipped to individual spreadsheet cells.
var (
	sansFaces  = [...]fontLoader{loadFace(liberationsansregular.TTF), loadFace(liberationsansbold.TTF), loadFace(liberationsansitalic.TTF), loadFace(liberationsansbolditalic.TTF)}
	serifFaces = [...]fontLoader{loadFace(liberationserifregular.TTF), loadFace(liberationserifbold.TTF), loadFace(liberationserifitalic.TTF), loadFace(liberationserifbolditalic.TTF)}
	monoFaces  = [...]fontLoader{loadFace(liberationmonoregular.TTF), loadFace(liberationmonobold.TTF), loadFace(liberationmonoitalic.TTF), loadFace(liberationmonobolditalic.TTF)}
)
