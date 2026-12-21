package docconvert

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"slices"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/hanxi/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestSlideMasterAndLayoutArtwork(t *testing.T) {
	const slide = "ppt/slides/a.xml"
	const relType = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	for _, tc := range []struct {
		name, slideFlag, layoutFlag string
		master                      bool
	}{
		{"shown", "", "", true}, {"hidden by slide", `showMasterSp="0"`, "", false}, {"hidden by layout", "", `showMasterSp="false"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := officeTestArchive(t, map[string]string{
				slide:                         `<sld ` + tc.slideFlag + `><cSld><spTree><sp><spPr><xfrm><off x="127000" y="3810000"/><ext cx="3810000" cy="635000"/></xfrm></spPr><txBody><p><r><t>Content</t></r></p></txBody></sp></spTree></cSld></sld>`,
				"ppt/slides/_rels/a.xml.rels": `<Relationships><Relationship Id="a" Type="` + relType + `slideLayout" Target="../slideLayouts/a.xml"/></Relationships>`,
				"ppt/slideLayouts/a.xml": `<sldLayout ` + tc.layoutFlag + `><cSld><spTree><sp><spPr><xfrm><off x="127000" y="2540000"/><ext cx="3810000" cy="635000"/></xfrm></spPr><txBody><p><r><t>Layout</t></r></p></txBody></sp>
 <sp><nvSpPr><nvPr><ph idx="3"/></nvPr></nvSpPr><txBody><p><r><t>Prompt</t></r></p></txBody></sp></spTree></cSld></sldLayout>`,
				"ppt/slideLayouts/_rels/a.xml.rels": `<Relationships><Relationship Id="a" Type="` + relType + `slideMaster" Target="../slideMasters/a.xml"/></Relationships>`,
				"ppt/slideMasters/a.xml": `<sldMaster><cSld><spTree><sp><spPr><xfrm><off x="127000" y="1270000"/><ext cx="3810000" cy="635000"/></xfrm></spPr><txBody><p><r><t>Master</t></r></p></txBody></sp>
 <sp><nvSpPr><cNvPr hidden="1"/></nvSpPr><txBody><p><r><t>Hidden</t></r></p></txBody></sp></spTree></cSld></sldMaster>`,
			})
			archive, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]*zip.File{}
			for _, file := range archive.File {
				files[file.Name] = file
			}
			ctx := t.Context()
			l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, make(map[OfficeWarning]bool))
			if err != nil {
				t.Fatal(err)
			}
			if err := l.pptSlide(files, slide, false, nil, pptTableStyleList{}, 1); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := l.write(&out); err != nil {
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
			text, err := page.Text(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(text.Text, "Master") != tc.master || strings.Count(text.Text, "Layout") != 1 || strings.Count(text.Text, "Content") != 1 ||
				strings.Contains(text.Text, "Prompt") || strings.Contains(text.Text, "Hidden") {
				t.Fatalf("unexpected layer visibility: %q", text.Text)
			}
		})
	}
}

func TestPPTTemplateShapeBudget(t *testing.T) {
	var template pptLayer
	template.Tree.Body = []byte(strings.Repeat("<pic/>", maxPPTShapes+1))
	if err := template.placeholders(t.Context(), nil, func(pptPlaceholderShape) {}); !errors.Is(err, ErrOfficeTooLarge) {
		t.Errorf("oversized template: %v", err)
	}
}

func TestPPTFreeformCubicPath(t *testing.T) {
	const body = `<custGeom><pathLst><path w="100" h="200" stroke="0"><moveTo><pt x="0" y="100"/></moveTo>
 <cubicBezTo><pt x="0" y="0"/><pt x="50" y="0"/><pt x="100" y="100"/></cubicBezTo><close/></path></pathLst></custGeom>`
	var geom pptCustomGeometry
	if err := xml.Unmarshal([]byte(body), &geom); err != nil {
		t.Fatal(err)
	}
	paths, err := geom.paths()
	if err != nil || len(paths) != 1 || !paths[0].NoStroke || len(paths[0].Segments) != 3 {
		t.Fatalf("paths %v, err %v", paths, err)
	}
	c := paths[0].Segments[1]
	if c.Op != slidegeom.CubicTo || c.Points[1].X != .5 || c.Points[2].Y != .5 {
		t.Fatalf("incorrect cubic: %+v", c)
	}
	geom.Paths[0].Commands[1].Points = geom.Paths[0].Commands[1].Points[:2]
	if paths, err := geom.paths(); err != nil || len(paths) != 0 {
		t.Fatal("incomplete cubic should not draw stray lines")
	}
}

func TestPPTGradientRetainsHardTransitions(t *testing.T) {
	var grad pptTableGradient
	if err := xml.Unmarshal([]byte(`<gradFill><gsLst>
 <gs pos="50000"><srgbClr val="FF0000"/></gs><gs pos="0"><srgbClr val="000000"/></gs>
 <gs pos="100000"><srgbClr val="FFFFFF"/></gs><gs pos="50000"><srgbClr val="0000FF"/></gs>
 </gsLst></gradFill>`), &grad); err != nil {
		t.Fatal(err)
	}
	g := pptTableThemeContext{}.gradient(&grad, pptTableRGB{}, 50, 50)
	if g == nil || len(g.Stops) != 4 || g.Stops[0].Position != 0 || g.Stops[3].Position != 1 || g.Stops[1].Color != 255 || g.Stops[2].Color != 0xff0000 {
		t.Fatalf("gradient: %+v", g)
	}
}

func TestPPTFontPlanOnlyUsesPresentationParts(t *testing.T) {
	input := officeTestArchive(t, map[string]string{
		"ppt/theme/theme1.xml":  `<fontScheme><majorFont><latin typeface="Calibri Light"/></majorFont></fontScheme>`,
		"ppt/slides/slide1.xml": `<rPr><latin typeface="Cambria"/></rPr>`,
		"word/document.xml":     `<rFonts ascii="Ignored"/>`,
	})
	names, err := PPTXFontNames(bytes.NewReader(input), int64(len(input)))
	if err != nil || !slices.Equal(names, []string{"calibri light", "cambria"}) {
		t.Fatalf("plan %v, err %v", names, err)
	}
}
