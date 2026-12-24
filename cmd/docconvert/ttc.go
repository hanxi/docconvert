package main

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// collectionFaceCount reports the number of faces in a font collection.
func collectionFaceCount(data []byte) (int, bool) {
	if len(data) < 12 || string(data[:4]) != "ttcf" {
		return 0, false
	}
	return int(binary.BigEndian.Uint32(data[8:12])), true
}

// collectionFace describes one face of a font collection without copying its
// tables. hasGlyf reports TrueType outlines, which the PDF writers need.
func collectionFace(collection []byte, index int) (family string, hasGlyf bool, err error) {
	dir, err := collectionDirectory(collection, index)
	if err != nil {
		return "", false, err
	}
	numTables := int(binary.BigEndian.Uint16(collection[dir+4 : dir+6]))
	for i := 0; i < numTables; i++ {
		record := collection[dir+12+16*i : dir+12+16*(i+1)]
		switch string(record[:4]) {
		case "glyf":
			hasGlyf = true
		case "name":
			start := int(binary.BigEndian.Uint32(record[8:12]))
			length := int(binary.BigEndian.Uint32(record[12:16]))
			if start < 0 || length < 0 || start+length > len(collection) {
				return "", false, errors.New("font collection has a truncated name table")
			}
			family = familyName(collection[start : start+length])
		}
	}
	return family, hasGlyf, nil
}

// extractCollectionFace returns one face of a TrueType or OpenType
// collection (.ttc/.otc) as a standalone sfnt program. Tables shared by the
// faces of the collection are copied once.
func extractCollectionFace(collection []byte, index int) ([]byte, error) {
	dir, err := collectionDirectory(collection, index)
	if err != nil {
		return nil, err
	}
	numTables := int(binary.BigEndian.Uint16(collection[dir+4 : dir+6]))
	headerLen := 12 + 16*numTables
	tablesLen := 0
	for i := 0; i < numTables; i++ {
		record := collection[dir+12+16*i : dir+12+16*(i+1)]
		length := int(binary.BigEndian.Uint32(record[12:16]))
		tablesLen += (length + 3) &^ 3
	}
	out := make([]byte, headerLen+tablesLen)
	copy(out[:4], collection[dir:dir+4])
	binary.BigEndian.PutUint16(out[4:6], uint16(numTables))
	entrySelector := 0
	for 1<<(entrySelector+1) <= numTables {
		entrySelector++
	}
	searchRange := 16 << entrySelector
	binary.BigEndian.PutUint16(out[6:8], uint16(searchRange))
	binary.BigEndian.PutUint16(out[8:10], uint16(entrySelector))
	binary.BigEndian.PutUint16(out[10:12], uint16(16*numTables-searchRange))
	position := headerLen
	for i := 0; i < numTables; i++ {
		record := collection[dir+12+16*i : dir+12+16*(i+1)]
		length := int(binary.BigEndian.Uint32(record[12:16]))
		start := int(binary.BigEndian.Uint32(record[8:12]))
		if length < 0 || start < 0 || start+length > len(collection) {
			return nil, errors.New("font collection has a truncated table")
		}
		table := collection[start : start+length]
		copy(out[position:], table)
		outRecord := out[12+16*i : 12+16*(i+1)]
		copy(outRecord[:4], record[:4])
		binary.BigEndian.PutUint32(outRecord[4:8], tableChecksum(table))
		binary.BigEndian.PutUint32(outRecord[8:12], uint32(position))
		binary.BigEndian.PutUint32(outRecord[12:16], uint32(length))
		position += (length + 3) &^ 3
	}
	return out, nil
}

// collectionDirectory returns the offset of the table directory of a face.
func collectionDirectory(collection []byte, index int) (int, error) {
	if len(collection) < 12 || string(collection[:4]) != "ttcf" {
		return 0, errors.New("not a font collection")
	}
	count := int(binary.BigEndian.Uint32(collection[8:12]))
	if index < 0 || index >= count {
		return 0, fmt.Errorf("font collection has %d faces, index %d is out of range", count, index)
	}
	offset := 12 + 4*index
	if offset+4 > len(collection) {
		return 0, errors.New("font collection is truncated")
	}
	dir := int(binary.BigEndian.Uint32(collection[offset : offset+4]))
	if dir < 0 || dir+12 > len(collection) {
		return 0, errors.New("font collection is truncated")
	}
	numTables := int(binary.BigEndian.Uint16(collection[dir+4 : dir+6]))
	if numTables == 0 || dir+12+16*numTables > len(collection) {
		return 0, errors.New("font collection has an invalid table directory")
	}
	return dir, nil
}

// familyName reads the first decodable family name from a name table.
func familyName(name []byte) string {
	if len(name) < 6 {
		return ""
	}
	count := int(binary.BigEndian.Uint16(name[2:4]))
	storage := int(binary.BigEndian.Uint16(name[4:6]))
	for i := 0; i < count; i++ {
		if 6+12*(i+1) > len(name) {
			break
		}
		record := name[6+12*i : 6+12*(i+1)]
		id := binary.BigEndian.Uint16(record[6:8])
		if id != 1 && id != 16 {
			continue
		}
		length := int(binary.BigEndian.Uint16(record[8:10]))
		start := storage + int(binary.BigEndian.Uint16(record[10:12]))
		if start < 0 || start+length > len(name) {
			continue
		}
		if value := decodeName(binary.BigEndian.Uint16(record[:2]), name[start:start+length]); value != "" {
			return value
		}
	}
	return ""
}

func decodeName(platform uint16, value []byte) string {
	switch platform {
	case 0, 3: // Unicode and Windows use UTF-16BE.
		if len(value)%2 != 0 {
			return ""
		}
		runes := make([]rune, 0, len(value)/2)
		for i := 0; i < len(value); i += 2 {
			runes = append(runes, rune(binary.BigEndian.Uint16(value[i:])))
		}
		return string(runes)
	case 1: // Macintosh Roman is close to Latin-1 for family names.
		runes := make([]rune, len(value))
		for i, b := range value {
			runes[i] = rune(b)
		}
		return string(runes)
	}
	return ""
}

// tableChecksum is the sum of the table as big-endian 32-bit words, padded
// with zeros to a multiple of four bytes.
func tableChecksum(table []byte) uint32 {
	var sum uint32
	for i := 0; i < len(table); i += 4 {
		var word [4]byte
		copy(word[:], table[i:])
		sum += binary.BigEndian.Uint32(word[:])
	}
	return sum
}
