package legacyppt

import (
	"slices"
	"strings"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
)

// FontNames reads the font directory of a compound presentation without
// decoding pictures or laying out slides. Conversion validates the document.
func FontNames(data []byte) []string {
	c, err := cfb.Open(data)
	if err != nil {
		return nil
	}
	var names []string
	add := func(s string) {
		if name := strings.ToLower(strings.TrimSpace(s)); name != "" {
			names = append(names, name)
		}
	}
	stream, err := readStream(c, documentStream)
	switch {
	case err != nil:
		stream, err := readStream(c, "PP40")
		if err != nil {
			return nil
		}
		file, err := parsePowerPoint4Stream(stream)
		if err != nil {
			return nil
		}
		zone := file.zoneReader(stream)
		doc := zone(uint32(file.docZoneID))
		if len(doc) < 106 {
			return nil
		}
		for _, f := range ppt4Fonts(zone(file.order.Uint32(doc[98:])), zone, file.order, 4) {
			add(f.name)
		}
	case isPowerPoint95(stream):
		doc, err := ppt95DocumentRecords(stream)
		if err != nil {
			return nil
		}
		env, err := ppt95Records(ppt95Find(doc, ppt95Environment))
		if err != nil {
			return nil
		}
		fonts, err := ppt95Fonts(ppt95Find(env, 2005))
		if err != nil {
			return nil
		}
		for _, f := range fonts {
			add(f.family)
		}
	default:
		_, doc, err := openDocument(c, stream)
		if err != nil {
			return nil
		}
		info, _ := find(doc, rtDocInfoList)
		fonts, _ := find(info, rtFontCollection)
		for _, name := range fontCollection(fonts) {
			add(name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}
