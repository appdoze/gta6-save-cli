package asav

import (
	"encoding/binary"
	"fmt"
)

// DecompressLZ4Block decompresses a raw LZ4 block into at most maxOut bytes.
// Guards against crafted/corrupt length overflows.
func DecompressLZ4Block(src []byte, expectedSize int) ([]byte, error) {
	if expectedSize < 0 || expectedSize > 256*1024*1024 {
		return nil, fmt.Errorf("invalid LZ4 expected output size %d", expectedSize)
	}
	out := make([]byte, 0, expectedSize)
	pos := 0
	for pos < len(src) {
		token := int(src[pos])
		pos++

		litLen := token >> 4
		if litLen == 15 {
			for {
				if pos >= len(src) {
					return nil, fmt.Errorf("truncated LZ4 literal length")
				}
				b := int(src[pos])
				pos++
				litLen += b
				if litLen > 256*1024*1024 {
					return nil, fmt.Errorf("LZ4 literal length overflow")
				}
				if b != 255 {
					break
				}
			}
		}
		if pos+litLen > len(src) {
			return nil, fmt.Errorf("truncated LZ4 literal payload (%d > %d)", pos+litLen, len(src))
		}
		out = append(out, src[pos:pos+litLen]...)
		pos += litLen
		if expectedSize > 0 && len(out) > expectedSize {
			return nil, fmt.Errorf("LZ4 output exceeded expected size %d", expectedSize)
		}
		if pos >= len(src) {
			break
		}
		if pos+2 > len(src) {
			return nil, fmt.Errorf("truncated LZ4 match offset")
		}
		offset := int(binary.LittleEndian.Uint16(src[pos : pos+2]))
		pos += 2
		if offset == 0 || offset > len(out) {
			return nil, fmt.Errorf("invalid LZ4 match offset %d (out=%d)", offset, len(out))
		}
		matchLen := (token & 0x0F) + 4
		if (token & 0x0F) == 15 {
			for {
				if pos >= len(src) {
					return nil, fmt.Errorf("truncated LZ4 match length")
				}
				b := int(src[pos])
				pos++
				matchLen += b
				if matchLen > 256*1024*1024 {
					return nil, fmt.Errorf("LZ4 match length overflow")
				}
				if b != 255 {
					break
				}
			}
		}
		if expectedSize > 0 && len(out)+matchLen > expectedSize {
			return nil, fmt.Errorf("LZ4 match output exceeded expected size %d", expectedSize)
		}
		start := len(out) - offset
		for i := 0; i < matchLen; i++ {
			out = append(out, out[start+i])
		}
	}
	return out, nil
}

// CompressLZ4Block compresses src into a valid raw LZ4 block using a fast 4-byte hash table.
func CompressLZ4Block(src []byte) []byte {
	n := len(src)
	if n == 0 {
		return nil
	}
	const (
		hashLog  = 14
		hashSize = 1 << hashLog
		minMatch = 4
		mfLimit  = 12
		lastLits = 5
	)
	var table [hashSize]int
	for i := range table {
		table[i] = -1
	}

	out := make([]byte, 0, n/2+64)
	anchor := 0
	pos := 0
	limit := n - mfLimit

	hash4 := func(i int) int {
		v := binary.LittleEndian.Uint32(src[i : i+4])
		return int((v * 2654435761) >> (32 - hashLog))
	}

	writeExtLen := func(val int) {
		for val >= 255 {
			out = append(out, 255)
			val -= 255
		}
		out = append(out, byte(val))
	}

	for pos < limit {
		h := hash4(pos)
		ref := table[h]
		table[h] = pos
		if ref < 0 || pos-ref > 65535 || binary.LittleEndian.Uint32(src[ref:ref+4]) != binary.LittleEndian.Uint32(src[pos:pos+4]) {
			pos++
			continue
		}
		// Match found! Extend forward
		matchLen := minMatch
		maxMatch := n - lastLits - pos
		for matchLen < maxMatch && src[ref+matchLen] == src[pos+matchLen] {
			matchLen++
		}
		litLen := pos - anchor
		tokPos := len(out)
		out = append(out, 0)
		litNib := litLen
		if litNib >= 15 {
			litNib = 15
			writeExtLen(litLen - 15)
		}
		out = append(out, src[anchor:pos]...)
		off := uint16(pos - ref)
		out = append(out, byte(off), byte(off>>8))

		mNib := matchLen - minMatch
		if mNib >= 15 {
			mNib = 15
			writeExtLen(matchLen - minMatch - 15)
		}
		out[tokPos] = byte((litNib << 4) | mNib)
		pos += matchLen
		anchor = pos
	}

	// Trailing literals
	litLen := n - anchor
	tokPos := len(out)
	out = append(out, 0)
	if litLen >= 15 {
		out[tokPos] = 0xF0
		writeExtLen(litLen - 15)
	} else {
		out[tokPos] = byte(litLen << 4)
	}
	out = append(out, src[anchor:n]...)
	return out
}
