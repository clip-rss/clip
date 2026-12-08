package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"
)

func iconFixture(picture []byte) []byte {
	data := make([]byte, 22+len(picture))
	binary.LittleEndian.PutUint16(data[2:], 1)
	binary.LittleEndian.PutUint16(data[4:], 1)
	data[6], data[7] = 2, 2
	binary.LittleEndian.PutUint32(data[14:], uint32(len(picture)))
	binary.LittleEndian.PutUint32(data[18:], 22)
	copy(data[22:], picture)
	return data
}

func TestFaviconICOPNGAndMalformedDirectory(t *testing.T) {
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	data := iconFixture(pngData.Bytes())
	decoded, err := decodeFaviconICO(data)
	if err != nil {
		t.Fatal(err)
	}
	if width, height := ui.ImageSize(decoded); width != 2 || height != 2 {
		t.Fatal("PNG-backed icon dimensions lost")
	}
	for _, invalid := range [][]byte{data[:5], data[:21], append([]byte(nil), data...)} {
		if len(invalid) > 21 {
			binary.LittleEndian.PutUint32(invalid[18:], 0xfffffff0)
		}
		if _, err := decodeFaviconICO(invalid); err == nil {
			t.Fatal("malformed directory accepted")
		}
	}
}

func TestFaviconDIBColorOrientationAndTransparency(t *testing.T) {
	for _, alpha := range []bool{false, true} {
		data := make([]byte, 40+16+8)
		binary.LittleEndian.PutUint32(data, 40)
		binary.LittleEndian.PutUint32(data[4:], 2)
		binary.LittleEndian.PutUint32(data[8:], 4)
		binary.LittleEndian.PutUint16(data[12:], 1)
		binary.LittleEndian.PutUint16(data[14:], 32)
		// DIB rows run bottom-up: blue below, red above.
		copy(data[40:], []byte{255, 0, 0, 0, 255, 0, 0, 0, 0, 0, 255, 0, 0, 0, 255, 0})
		if alpha {
			for _, offset := range []int{43, 47, 51, 55} {
				data[offset] = 128
			}
		} else {
			data[60] = 0x80
		}
		decoded, err := decodeIconDIB(data)
		if err != nil {
			t.Fatal(err)
		}
		wantAlpha := uint8(0)
		if alpha {
			wantAlpha = 128
		}
		if got := decoded.NRGBAAt(0, 0); got != (color.NRGBA{R: 255, A: wantAlpha}) {
			t.Fatalf("top pixel=%+v alpha=%t", got, alpha)
		}
		bottom := decoded.NRGBAAt(0, 1)
		if bottom.B != 255 || bottom.R != 0 {
			t.Fatal("DIB row orientation reversed")
		}
		if _, err := decodeFaviconICO(iconFixture(data)); err != nil {
			t.Fatal(err)
		}
		if _, err := decodeIconDIB(data[:44]); err == nil {
			t.Fatal("truncated pixels accepted")
		}
	}
}
