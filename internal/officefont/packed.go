// Package officefont reads the bundled TrueType assets used by native and
// browser conversions.
package officefont

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
)

const MaxSize = 16 << 20

// Unpack accepts the gzip asset or an already decoded HTTP response.
// Bound both the download and its expansion before parsing a font.
func Unpack(data []byte) []byte {
	if len(data) < 4 || len(data) > MaxSize {
		return nil
	}
	if bytes.HasPrefix(data, []byte{0x1f, 0x8b}) {
		// The packaged assets contain a single gzip member. Read one byte
		// past ISIZE to verify the trailer without growing the WASM heap
		// through a series of progressively larger copies.
		size := int64(binary.LittleEndian.Uint32(data[len(data)-4:]))
		if size < 4 || size > MaxSize {
			return nil
		}
		reader, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil
		}
		defer reader.Close()
		unpacked := bytes.NewBuffer(make([]byte, 0, size+bytes.MinRead))
		n, err := io.CopyN(unpacked, reader, size+1)
		if err != io.EOF || n != size {
			return nil
		}
		data = unpacked.Bytes()
	}
	if !bytes.HasPrefix(data, []byte{0, 1, 0, 0}) {
		return nil
	}
	return data
}
