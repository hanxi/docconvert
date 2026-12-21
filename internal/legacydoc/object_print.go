package legacydoc

import (
	"context"
	"strconv"
	"strings"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
	"github.com/hanxi/docconvert/internal/officeart"
)

type objectPrints struct {
	container *cfb.Container
	byID      map[uint32]*printPresentation
	usedBytes int64
}

type printPresentation struct {
	emf, wmf cfb.Entry
	image    officeart.Picture
}

// MS-DOC EPrint and Print streams are optional, higher resolution versions
// of an OLE object's saved display picture. Only inspect these two streams
// in the document's own ObjectPool. mscfb strips the leading control byte.
func (p *objectPrints) index() {
	p.byID = make(map[uint32]*printPresentation)
	for _, entry := range p.container.Entries() {
		if entry.IsStorage || len(entry.Path) != 3 || !strings.EqualFold(entry.Path[0], "ObjectPool") || !strings.HasPrefix(entry.Path[1], "_") {
			continue
		}
		emf := strings.EqualFold(entry.Name(), "EPRINT")
		if !emf && !strings.EqualFold(entry.Name(), "PRINT") {
			continue
		}
		id, err := strconv.ParseUint(entry.Path[1][1:], 10, 32)
		if err != nil || strconv.FormatUint(id, 10) != entry.Path[1][1:] {
			continue
		}
		item := p.byID[uint32(id)]
		if item == nil {
			item = &printPresentation{}
			p.byID[uint32(id)] = item
		}
		if emf {
			item.emf = entry
		} else {
			item.wmf = entry
		}
	}
	p.container = nil
}

func (p *objectPrints) lookup(ctx context.Context, id uint32) officeart.Picture {
	if p.container != nil {
		p.index()
	}
	item := p.byID[id]
	if item == nil {
		return officeart.Picture{}
	}
	if !item.image.Empty() {
		return item.image
	}
	// Cache failures too. A missing or corrupt print stream leaves the
	// original inline picture available as the screen fallback.
	delete(p.byID, id)
	const maxBytes = 64 << 20
	for i, entry := range []cfb.Entry{item.emf, item.wmf} {
		if entry.Size <= 0 || entry.Size > officeart.MaxMetafileBytes || entry.Size > maxBytes-p.usedBytes || ctx.Err() != nil {
			continue
		}
		p.usedBytes += entry.Size
		data, err := entry.Read(officeart.MaxMetafileBytes, "Word object print presentation")
		if err != nil {
			continue
		}
		if i == 1 {
			// PRINT starts with an 8-byte MFPF followed by a WMF.
			if len(data) <= 8 {
				continue
			}
			data = data[8:]
		}
		image, err := officeart.DecodeWindowsMetafile(ctx, data, nil)
		if err != nil || image.Empty() || int64(len(image.Vector)) > maxBytes-p.usedBytes {
			continue
		}
		p.usedBytes += int64(len(image.Vector))
		item.image = image
		p.byID[id] = item
		return image
	}
	return officeart.Picture{}
}
