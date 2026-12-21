package legacyppt

import (
	"os"
	"slices"
	"testing"
)

func readPrintDeck(t *testing.T, filename string, count int) []Slide {
	t.Helper()
	data, err := os.ReadFile("../../testdata/legacy/" + filename)
	if err != nil {
		t.Fatal(err)
	}
	slides, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != count {
		t.Fatalf("%d slides, want %d", len(slides), count)
	}
	return slides
}

func TestPowerPointMasterUsesActiveSchemeAndDingbat(t *testing.T) {
	slides := readPrintDeck(t, "unc-oxford2001.ppt", 38)
	var title, list, body bool
	for _, s := range slides {
		for _, e := range s.Elements {
			if e.TextBox == nil {
				continue
			}
			for _, p := range e.TextBox.Paragraphs {
				switch p.Text {
				case "JISC Strategy":
					title = p.Color == (TextColor{RGB: 0x616b00, Set: true})
				case "Background":
					list = p.Bullet == '●' && p.BulletColor == (TextColor{RGB: 0xff00ff, Set: true})
				case "Assumes print and electronic media will coexist":
					body = p.FirstMargin == 0 && p.LeftMargin == 27
				}
			}
		}
	}
	if !title || !list || !body {
		t.Errorf("title color %v, list marker %v, hanging bullet %v", title, list, body)
	}
}

func TestPowerPoint4FitSlotsKeepTextInFrontOfBackground(t *testing.T) {
	mac := readPrintDeck(t, "unc-oxford.ppt", 38)
	if len(mac[0].Elements) < 2 || !mac[0].Elements[0].TextBox.FitPlaceholder || !mac[0].Elements[1].TextBox.FitPlaceholder {
		t.Error("lost title or subtitle slot")
	}
	win := readPrintDeck(t, "PowerPoint4.pp40.ppt", 87)
	es := win[1].Elements
	if len(es) < 3 || es[0].Text != "Q" || es[0].TextBox.FitPlaceholder || !es[2].TextBox.FitPlaceholder {
		t.Error("question backdrop should stay unscaled and below the body text")
	}
}

func TestPowerPointImageAndBackgroundGeometry(t *testing.T) {
	// Bounds and fill types independently read from the original files
	// with Apache POI HSLF. The three vector images have square frames.
	pictures := readPrintDeck(t, "pictures.ppt", 5)
	want := [][4]float64{{0, 0, 192, 176}, {0, 0, 130, 92}, {50, 50, 200, 200}, {50, 50, 200, 200}, {50, 50, 200, 200}}
	for i, page := range pictures {
		if page.Width != 792 || page.Height != 612 || len(page.Elements) != 1 {
			t.Fatalf("slide %d has unexpected geometry", i+1)
		}
		e := page.Elements[0]
		if got := [4]float64{e.Transform.X, e.Transform.Y, e.Width, e.Height}; got != want[i] || e.Image.Empty() || i >= 2 && len(e.Image.Vector) == 0 {
			t.Errorf("slide %d picture %v, want %v", i+1, got, want[i])
		}
	}
	b := readPrintDeck(t, "backgrounds.ppt", 4)
	for i, s := range b {
		if len(s.Elements) != 1 || s.Background == nil {
			t.Fatalf("slide %d needs the background and foreground shape", i+1)
		}
		r := s.Elements[0]
		if r.Width != 200 || r.Height != 200 || r.Transform.X != 100 || r.Transform.Y != 100 {
			t.Errorf("slide %d foreground rectangle misplaced", i+1)
		}
	}
	if b[0].Background.Image.Empty() || b[0].Background.Tile != nil ||
		b[1].Background.Tile == nil || !b[1].Background.Tile.Pattern || !b[1].Elements[0].SlideFill ||
		b[2].Background.Tile == nil || b[2].Background.Tile.Pattern || b[2].Elements[0].Image.Empty() ||
		b[3].Background.Rectangular == nil || b[3].Elements[0].Gradient == nil {
		t.Error("expected stretched, patterned, tiled, and gradient fills")
	}
}

func TestFontNamesFromCompoundPresentations(t *testing.T) {
	for _, tc := range []struct{ file, family string }{
		{"PowerPoint4.pp40.ppt", "arial black"},
		{"PPT95.ppt", "tahoma"},
		{"SampleShow.ppt", "calibri"},
		{"WithMaster.ppt", "calibri"},
		{"bug55030.ppt", "宋体"},
	} {
		data, err := os.ReadFile("../../testdata/legacy/" + tc.file)
		if err != nil {
			t.Fatal(err)
		}
		names := FontNames(data)
		if !slices.Contains(names, tc.family) || !slices.IsSorted(names) {
			t.Errorf("%s: font collection %v, expected %s", tc.file, names, tc.family)
		}
	}
	if len(FontNames([]byte("Cambria"))) != 0 {
		t.Error("text outside a font table must not trigger a font request")
	}
}
