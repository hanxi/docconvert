//go:build minimal_fonts

package winmetafile

// Use the renderer's existing Go faces for vector text.
var (
	sansFaces  = defaultFaces[:4]
	serifFaces = defaultFaces[:4]
	monoFaces  = defaultFaces[4:]
)
