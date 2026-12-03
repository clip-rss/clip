package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/bmp"
)

// ICO contains either PNG pictures or bottom-up DIBs with a separate AND
// transparency mask. Prefer a small picture appropriate for the 16-DIP icon.
func decodeFaviconICO(data []byte) (ui.ImageSource, error) {
	u16 := binary.LittleEndian.Uint16
	u32 := binary.LittleEndian.Uint32
	if len(data) < 6 || u16(data) != 0 || u16(data[2:]) != 1 {
		return nil, fmt.Errorf("not an ICO")
	}
	count := int(u16(data[4:]))
	if count == 0 || count > (len(data)-6)/16 {
		return nil, fmt.Errorf("invalid ICO directory")
	}
	var best ui.ImageSource
	bestScore := int(^uint(0) >> 1)
	for i := 0; i < count; i++ {
		entry := data[6+i*16 : 6+(i+1)*16]
		length, offset := uint64(u32(entry[8:])), uint64(u32(entry[12:]))
		if length == 0 || offset < uint64(6+16*count) || offset+length > uint64(len(data)) {
			continue
		}
		picture := data[offset : offset+length]
		var decoded ui.ImageSource
		if config, _, err := image.DecodeConfig(bytes.NewReader(picture)); err == nil {
			if config.Width <= 0 || config.Height <= 0 || config.Width > 256 || config.Height > 256 {
				continue
			}
			decoded, _ = ui.DecodeImage(picture)
		} else if bitmap, err := decodeIconDIB(picture); err == nil {
			decoded = ui.NewBitmap(bitmap)
		}
		if decoded == nil {
			continue
		}
		width, height := ui.ImageSize(decoded)
		score := int(width + height)
		if width < 32 || height < 32 {
			score += 1024
		}
		if score < bestScore {
			best, bestScore = decoded, score
		}
	}
	if best == nil {
		return nil, fmt.Errorf("ICO has no supported picture")
	}
	return best, nil
}

func decodeIconDIB(data []byte) (*image.NRGBA, error) {
	u16, u32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	if len(data) < 40 || u32(data) != 40 || u16(data[12:]) != 1 || u32(data[16:]) != 0 {
		return nil, fmt.Errorf("unsupported icon DIB")
	}
	width, doubled := int(int32(u32(data[4:]))), int(int32(u32(data[8:])))
	depth := int(u16(data[14:]))
	if width <= 0 || width > 256 || doubled <= 0 || doubled > 512 || doubled%2 != 0 {
		return nil, fmt.Errorf("invalid icon dimensions")
	}
	if depth != 1 && depth != 4 && depth != 8 && depth != 24 && depth != 32 {
		return nil, fmt.Errorf("unsupported icon depth")
	}
	height := doubled / 2
	palette := 0
	if depth <= 8 {
		palette = int(u32(data[32:]))
		if palette == 0 {
			palette = 1 << depth
		}
		if palette > 1<<depth {
			return nil, fmt.Errorf("invalid icon palette")
		}
	}
	pixels := 40 + palette*4
	stride := (width*depth + 31) / 32 * 4
	maskStride := (width + 31) / 32 * 4
	maskOffset := pixels + stride*height
	if maskOffset > len(data) {
		return nil, fmt.Errorf("truncated icon pixels")
	}
	// The BMP decoder handles palettes and BGR colors. Its container header
	// points at the existing DIB pixels; icon height includes the AND mask.
	bmpData := make([]byte, 14+maskOffset)
	copy(bmpData, "BM")
	binary.LittleEndian.PutUint32(bmpData[2:], uint32(len(bmpData)))
	binary.LittleEndian.PutUint32(bmpData[10:], uint32(14+pixels))
	copy(bmpData[14:], data[:maskOffset])
	binary.LittleEndian.PutUint32(bmpData[22:], uint32(height))
	decoded, err := bmp.Decode(bytes.NewReader(bmpData))
	if err != nil {
		return nil, err
	}
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	hasAlpha := false
	if depth == 32 {
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				hasAlpha = hasAlpha || data[pixels+y*stride+x*4+3] != 0
			}
		}
	}
	hasMask := len(data)-maskOffset >= maskStride*height
	if !hasAlpha && !hasMask {
		return nil, fmt.Errorf("truncated icon transparency mask")
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			pixel := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			pixel.A = 255
			if hasAlpha {
				pixel.A = data[pixels+(height-1-y)*stride+x*4+3]
			} else if data[maskOffset+(height-1-y)*maskStride+x/8]&(0x80>>uint(x%8)) != 0 {
				pixel.A = 0
			}
			result.SetNRGBA(x, y, pixel)
		}
	}
	return result, nil
}
