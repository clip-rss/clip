package main

import (
	"encoding/binary"
	"fmt"
)

// Inspect GIF blocks before DecodeAll allocates every palette frame. Include
// the canvas, disposal buffer, and player's frame queue in the decoded cap.
func readerGIFBudget(data []byte) (int64, error) {
	if len(data) < 13 {
		return 0, fmt.Errorf("invalid GIF header")
	}
	canvas := int64(binary.LittleEndian.Uint16(data[6:8])) * int64(binary.LittleEndian.Uint16(data[8:10]))
	budget := canvas * 16
	pos, frames := 13, 0
	if data[10]&0x80 != 0 {
		pos += 3 * (1 << ((data[10] & 7) + 1))
	}
	skip := func() bool {
		for pos < len(data) {
			n := int(data[pos])
			pos++
			if n == 0 {
				return true
			}
			pos += n
		}
		return false
	}
	for pos < len(data) {
		tag := data[pos]
		pos++
		switch tag {
		case 0x3b:
			if frames > 0 && budget <= 64<<20 {
				return budget, nil
			}
			return 0, fmt.Errorf("GIF exceeds decoded memory limit")
		case 0x21:
			pos++
			if !skip() {
				return 0, fmt.Errorf("invalid GIF extension")
			}
		case 0x2c:
			if pos+9 > len(data) {
				return 0, fmt.Errorf("invalid GIF frame")
			}
			budget += int64(binary.LittleEndian.Uint16(data[pos+4:pos+6]))*int64(binary.LittleEndian.Uint16(data[pos+6:pos+8])) + 1024
			frames++
			if budget > 64<<20 || frames > 1000 {
				return 0, fmt.Errorf("GIF exceeds decoded memory limit")
			}
			flags := data[pos+8]
			pos += 9
			if flags&0x80 != 0 {
				pos += 3 * (1 << ((flags & 7) + 1))
			}
			pos++
			if !skip() {
				return 0, fmt.Errorf("invalid GIF frame data")
			}
		default:
			return 0, fmt.Errorf("invalid GIF block")
		}
	}
	return 0, fmt.Errorf("incomplete GIF")
}
