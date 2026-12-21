package biff

import (
	"encoding/binary"
	"testing"
)

func TestCellPaintVersions(t *testing.T) {
	if p := biff2Paint(0x98); p.Pattern != 2 || p.Borders[Left].Style != 1 || p.Borders[Right].Style != 1 || p.Borders[Top].Style != 0 {
		t.Errorf("BIFF2 paint: %+v", p)
	}
	var data [20]byte
	le := binary.LittleEndian
	le.PutUint16(data[6:], 1|13<<6|25<<11)
	copy(data[8:], []byte{0x41, 0xc2, 0x4b, 0x54})
	if p := biff34Paint(data[:]); p.Pattern != 1 || p.Foreground != 13 || p.Background != 25 || p.Borders[Top] != (Border{1, 8}) || p.Borders[Left] != (Border{2, 24}) || p.Borders[Bottom] != (Border{3, 9}) || p.Borders[Right] != (Border{4, 10}) {
		t.Errorf("BIFF3/4 paint: %+v", p)
	}
	le.PutUint32(data[8:], 13|65<<7|1<<16|2<<22|12<<25)
	le.PutUint32(data[12:], 3|4<<3|5<<6|9<<9|10<<16|11<<23)
	if p := biff5Paint(data[:]); p.Pattern != 1 || p.Foreground != 13 || p.Background != 65 || p.Borders[Bottom] != (Border{2, 12}) || p.Borders[Top] != (Border{3, 9}) || p.Borders[Left] != (Border{4, 10}) || p.Borders[Right] != (Border{5, 11}) {
		t.Errorf("BIFF5 paint: %+v", p)
	}
	le.PutUint32(data[10:], 1|2<<4|3<<8|4<<12|12<<16|13<<23|3<<30)
	le.PutUint32(data[14:], 14|15<<7|16<<14|9<<21|1<<26)
	le.PutUint16(data[18:], 42|65<<7)
	p := biff8Paint(data[:])
	if p.Pattern != 1 || p.Foreground != 42 || p.Background != 65 || p.Borders != [6]Border{{3, 14}, {1, 12}, {4, 15}, {2, 13}, {9, 16}, {9, 16}} {
		t.Errorf("BIFF8 paint: %+v", p)
	}
}

func TestBlankRecordsKeepVisibleBordersAndInheritedFill(t *testing.T) {
	var base, decorated CellPaint
	base.fill(1, 13, 65)
	base.line(Top, 2, 10)
	decorated.line(Bottom, 1, 8)
	sink := &oldTestSink{}
	wb := workbook{ctx: t.Context(), sink: sink, xfs: []cellXF{
		{flags: 4, paint: base},
		{used: 0x20, paint: decorated},
		{used: 0x60},
	}}
	wb.stream = oldRec(recBOF, []byte{0, 6, 0x10, 0})
	wb.stream = append(wb.stream, oldRec(recBlank, []byte{0, 0, 0, 0, 1, 0})...)
	wb.stream = append(wb.stream, oldRec(recMulBlank, []byte{1, 0, 1, 0, 1, 0, 2, 0, 1, 0, 3, 0})...)
	wb.stream = append(wb.stream, oldRec(recMulBlank, []byte{1, 0, 0xff, 0, 1, 0, 1, 0, 0, 1})...) // invalid last column
	wb.stream = append(wb.stream, oldRec(recEOF, nil)...)
	if err := wb.readSheet(boundSheet{}); err != nil {
		t.Fatal(err)
	}
	if len(sink.formats) != 3 {
		t.Fatalf("got %d decorated blanks, want 3", len(sink.formats))
	}
	for i, f := range sink.formats {
		if sink.cells[i] != "" || f.Paint.Foreground != 13 || f.Paint.Borders[Bottom].Style != 1 || f.Paint.Borders[Top].Style != 0 {
			t.Errorf("unwanted paint after XF inheritance: %+v", f.Paint)
		}
	}
}

func TestEarlyBlankLineWithoutText(t *testing.T) {
	style := make([]byte, 12)
	style[3], style[10] = 0x20, 0x41
	stream := oldRec(0x0209, []byte{0, 0, 0x10, 0})
	stream = append(stream, oldRec(0x0243, style)...)
	stream = append(stream, oldRec(0x0201, make([]byte, 6))...)
	stream = append(stream, oldRec(recEOF, nil)...)
	var sink oldTestSink
	if ok, err := ReadOld(t.Context(), stream, &sink); err != nil || !ok {
		t.Fatalf("reading BIFF3: %v", err)
	}
	if len(sink.formats) != 1 || sink.cells[0] != "" || sink.formats[0].Paint.Borders[Bottom] != (Border{1, 8}) {
		t.Errorf("missing blank cell border: %+v", sink.formats)
	}
}
