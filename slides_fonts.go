package docconvert

import "github.com/hanxi/docconvert/internal/legacydoc"

type pptTypeface struct {
	Name string `xml:"typeface,attr"`
}

func (l *layout) pptFace(theme pptTableThemeContext, family string, appearance pptTextAppearance) legacydoc.FontFace {
	switch family {
	case "+mj-lt":
		family = theme.Theme.Elements.Major.Name
	case "", "+mn-lt":
		family = theme.Theme.Elements.Minor.Name
	}
	return officeTextFace(family, appearance.Bold, appearance.Italic)
}
