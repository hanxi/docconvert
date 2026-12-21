package officefont

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"testing"
)

func TestUnpack(t *testing.T) {
	font := []byte{0, 1, 0, 0, 42}
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	if _, err := w.Write(font); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data := packed.Bytes()
	for _, input := range [][]byte{font, data} {
		if !bytes.Equal(Unpack(input), font) {
			t.Fatal("failed to read a packed or decoded font")
		}
	}
	wrongCRC := bytes.Clone(data)
	wrongCRC[len(data)-8] ^= 1
	wrongSize := bytes.Clone(data)
	binary.LittleEndian.PutUint32(wrongSize[len(data)-4:], 4)
	tooLarge := bytes.Clone(data)
	binary.LittleEndian.PutUint32(tooLarge[len(data)-4:], MaxSize+1)
	for _, invalid := range [][]byte{nil, []byte("<html>"), data[:3], data[:len(data)-1], wrongCRC, wrongSize, tooLarge} {
		if Unpack(invalid) != nil {
			t.Errorf("accepted invalid font %x", invalid)
		}
	}
}
