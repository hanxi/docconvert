package legacydoc

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/render"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
)

func TestEmbeddedPictureThroughCharacterProperties(t *testing.T) {
	le := binary.LittleEndian
	doc := document{
		stream:  make([]byte, fkpSize),
		pieces:  []piece{{cpStart: 0, cpEnd: 1, fc: 100, compressed: true}},
		bteChpx: []byte{100, 0, 0, 0, 101, 0, 0, 0, 0, 0, 0, 0},
	}
	le.PutUint32(doc.stream, 100)
	le.PutUint32(doc.stream[4:], 101)
	doc.stream[8] = 10 // CHPX starts at byte 20.
	doc.stream[20] = 6
	le.PutUint16(doc.stream[21:], 0x6A03)
	le.PutUint32(doc.stream[23:], 2)
	doc.stream[fkpSize-1] = 1

	const png = "\x89PNG\r\n\x1a\n"
	blip := make([]byte, 8+17+len(png))
	le.PutUint16(blip[2:], 0xF01E)
	le.PutUint32(blip[4:], uint32(len(blip)-8))
	copy(blip[25:], png)
	shape := make([]byte, 8+16+20)
	le.PutUint16(shape, 0x000f)
	le.PutUint16(shape[2:], 0xf004)
	le.PutUint32(shape[4:], uint32(len(shape)-8))
	fsp := shape[8:24]
	le.PutUint16(fsp, 0x04b2)
	le.PutUint16(fsp[2:], 0xf00a)
	le.PutUint32(fsp[4:], 8)
	le.PutUint32(fsp[8:], 1025)
	le.PutUint32(fsp[12:], 0x0a00|wordFlipV)
	fopt := shape[24:]
	le.PutUint16(fopt, 0x0023)
	le.PutUint16(fopt[2:], 0xf00b)
	le.PutUint32(fopt[4:], 12)
	le.PutUint16(fopt[8:], 0x0102)
	le.PutUint32(fopt[10:], 0xffffc000) // A negative left crop extends the frame.
	le.PutUint16(fopt[14:], 0x0004)
	le.PutUint32(fopt[16:], 90*65536)
	pic := make([]byte, 68)
	le.PutUint32(pic, uint32(len(pic)+len(shape)+len(blip)))
	le.PutUint16(pic[4:], 68)
	le.PutUint16(pic[6:], 0x0064)
	le.PutUint16(pic[28:], 1440)
	le.PutUint16(pic[30:], 1440)
	le.PutUint16(pic[32:], 1000)
	le.PutUint16(pic[34:], 500)
	doc.data = append([]byte{0, 0}, pic...)
	doc.data = append(doc.data, shape...)
	doc.data = append(doc.data, blip...)

	image, err := doc.pictureAt(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if image.Width != 72 || image.Height != 36 || string(image.Data.Raster) != png ||
		image.Style.Crop.Left != -.25 || image.Style.Rotation != 90 || !image.Style.FlipV || image.Style.FlipH {
		t.Fatalf("unexpected inline picture %#v", image)
	}

	doc.data = doc.data[:len(doc.data)-1]
	if _, err := doc.pictureAt(t.Context(), 0); err == nil {
		t.Fatal("expected an error for a truncated embedded picture")
	}
}

// Independently rendered vector templates may have different creation
// timestamps. Compare their visible artwork, including the sheet grid.
func olePreviewPNG(t *testing.T, vector []byte) []byte {
	t.Helper()
	ctx := t.Context()
	doc, err := pdf.Open(ctx, bytes.NewReader(vector), int64(len(vector)))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	if n := doc.NumPages(); n != 1 {
		t.Fatalf("OLE preview has %d pages", n)
	}
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := render.NewRenderer(render.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var png bytes.Buffer
	opts := render.PageOptions{DPI: 96, Background: "white", MaxPixels: 4_000_000}
	if err := renderer.EncodeTo(ctx, &png, page, opts, "png", 0); err != nil {
		t.Fatal(err)
	}
	return png.Bytes()
}

func TestOLEPrintPresentationAndScreenFallback(t *testing.T) {
	input, err := os.ReadFile("../../testdata/legacy/FloatingPictures.doc")
	if err != nil {
		t.Fatal(err)
	}
	c, err := cfb.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := parse(t.Context(), c, 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	for cp, mark := range doc.text {
		if cp == 0 || mark != 0x01 || doc.text[cp-1] != 0x14 {
			continue
		}
		id, ole, ok := doc.pictureLocation(cp - 1)
		if !ole {
			continue
		}
		if !ok || id != 1207591883 {
			t.Fatalf("unexpected OLE field id=%d ole=%t ok=%t", id, ole, ok)
		}
		printed, err := doc.pictureAt(t.Context(), cp)
		if err != nil {
			t.Fatal(err)
		}
		used := doc.prints.usedBytes
		if used == 0 || len(printed.Data.Vector) == 0 || !bytes.Equal(doc.prints.lookup(t.Context(), id).Vector, printed.Data.Vector) || doc.prints.usedBytes != used {
			t.Fatal("expected a cached vector print presentation")
		}
		// The display preview includes grid lines. The separate print
		// record omits them, but uses the same saved Word picture frame.
		doc.prints = objectPrints{}
		screen, err := doc.pictureAt(t.Context(), cp)
		if err != nil {
			t.Fatal(err)
		}
		preview := olePreviewPNG(t, screen.Data.Vector)
		if bytes.Equal(olePreviewPNG(t, printed.Data.Vector), preview) || printed.Width != screen.Width || printed.Height != screen.Height || printed.Style != screen.Style {
			t.Error("expected distinct artwork in the same picture frame")
		}
		doc.prints = objectPrints{container: c}
		doc.prints.index()
		entry := doc.prints.byID[id]
		if entry == nil {
			t.Fatal("missing ObjectPool stream")
		}
		entry.emf.Size = 4 // truncate the print stream
		fallback, err := doc.pictureAt(t.Context(), cp)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(olePreviewPNG(t, fallback.Data.Vector), preview) || fallback.Width != screen.Width || fallback.Height != screen.Height || fallback.Style != screen.Style {
			t.Error("broken print stream should use the display picture in the original frame")
		}
		return
	}
	t.Fatal("missing inline OLE picture")
}
