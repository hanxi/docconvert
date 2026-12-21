package biff

import "encoding/binary"

// CellPaint retains palette indices until the workbook palette is available.
// A zero value has no printable decoration, including on a BLANK record.
type CellPaint struct {
	Borders                         [6]Border
	Pattern, Foreground, Background byte
}

type Border struct {
	Style, Color byte
}

const (
	Top = iota
	Left
	Bottom
	Right
	DiagonalDown
	DiagonalUp
)

func (p *CellPaint) line(side int, style, color uint32) {
	if style > 0 && style <= 13 {
		p.Borders[side] = Border{byte(style), byte(color) & 0x7f}
	}
}

func (p *CellPaint) fill(pattern, foreground, background uint32) {
	if pattern > 0 && pattern <= 18 {
		p.Pattern, p.Foreground, p.Background = byte(pattern), byte(foreground)&0x7f, byte(background)&0x7f
	}
}

// XF_USED_ATTRIB bits mark explicit cell attributes but *unused* style
// attributes. Borders and fill are inherited independently.
func (p *CellPaint) inherit(used byte, parent CellPaint, parentUsed byte) {
	if (used|parentUsed)&0x20 == 0 {
		p.Borders = parent.Borders
	}
	if (used|parentUsed)&0x40 == 0 {
		p.Pattern, p.Foreground, p.Background = parent.Pattern, parent.Foreground, parent.Background
	}
}

func biff2Paint(flags byte) (p CellPaint) {
	for i, side := range [...]int{Left, Right, Top, Bottom} {
		if flags&(8<<i) != 0 {
			p.line(side, 1, 0)
		}
	}
	if flags&0x80 != 0 {
		p.fill(2, 0, 1)
	}
	return p
}

// BIFF3 and BIFF4 pack a three-bit line style and a five-bit color in
// each byte. Palette indices 24 and 25 are the automatic text and paper.
func biff34Paint(data []byte) (p CellPaint) {
	area := uint32(binary.LittleEndian.Uint16(data[6:]))
	p.fill(area&63, (area>>6)&31, area>>11)
	for side, b := range data[8:12] {
		p.line(side, uint32(b&7), uint32(b>>3))
	}
	return p
}

func biff5Paint(data []byte) (p CellPaint) {
	a, b := binary.LittleEndian.Uint32(data[8:]), binary.LittleEndian.Uint32(data[12:])
	p.fill((a>>16)&63, a, a>>7)
	p.line(Bottom, (a>>22)&7, a>>25)
	p.line(Top, b&7, b>>9)
	p.line(Left, (b>>3)&7, b>>16)
	p.line(Right, (b>>6)&7, b>>23)
	return p
}

func biff8Paint(data []byte) (p CellPaint) {
	a, b := binary.LittleEndian.Uint32(data[10:]), binary.LittleEndian.Uint32(data[14:])
	c := uint32(binary.LittleEndian.Uint16(data[18:]))
	p.fill(b>>26, c, c>>7)
	p.line(Left, a&15, a>>16)
	p.line(Right, (a>>4)&15, a>>23)
	p.line(Top, (a>>8)&15, b)
	p.line(Bottom, (a>>12)&15, b>>7)
	if a&(1<<30) != 0 {
		p.line(DiagonalDown, (b>>21)&15, b>>14)
	}
	if a&(1<<31) != 0 {
		p.line(DiagonalUp, (b>>21)&15, b>>14)
	}
	return p
}
