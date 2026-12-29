package legacydoc

type FontFace uint8

const (
	DefaultFont FontFace = iota
	DejaVuSans
	DejaVuSansBold
	NotoSansGothic
	DejaVuSansOblique
	DejaVuSansBoldOblique
	DejaVuSansMono
	DomitianRoman
	DomitianBold
	DomitianItalic
	DomitianBoldItalic
	HerosCondensed
	HerosCondensedBold
	HerosCondensedItalic
	HerosCondensedBoldItalic
	CJKFallback
	LiberationSerif
	LiberationSerifBold
	LiberationSerifItalic
	LiberationSerifBoldItalic
	LiberationSans
	LiberationSansBold
	LiberationSansItalic
	LiberationSansBoldItalic
	LiberationMono
	LiberationMonoBold
	LiberationMonoItalic
	LiberationMonoBoldItalic
	Carlito
	CarlitoBold
	CarlitoItalic
	CarlitoBoldItalic
	Caladea
	CaladeaBold
	CaladeaItalic
	CaladeaBoldItalic
	NotoSansSCBold
)

// DocumentFont starts the per-document range. Each face reserves the low
// two bits for bold and italic, in the same order as the built-in families.
const DocumentFont FontFace = 64

func (f FontFace) Bold() bool {
	if f >= DocumentFont {
		return f&1 != 0
	}
	switch f {
	case DejaVuSansBold, DejaVuSansBoldOblique, DomitianBold, DomitianBoldItalic,
		HerosCondensedBold, HerosCondensedBoldItalic, LiberationSerifBold, LiberationSerifBoldItalic,
		LiberationSansBold, LiberationSansBoldItalic, LiberationMonoBold, LiberationMonoBoldItalic,
		CarlitoBold, CarlitoBoldItalic, CaladeaBold, CaladeaBoldItalic, NotoSansSCBold:
		return true
	}
	return false
}
