//go:build windows

package main

import "testing"

func TestBadgeMaskAndPixels(t *testing.T) {
	mask, pixels := probeBadgePixels()
	if len(mask) != 32 || len(pixels) != 1024 {
		t.Fatal("invalid icon buffers")
	}
	if mask[0] != 255 || pixels[3] != 0 {
		t.Fatal("corner must remain transparent")
	}
	offset := (8*16 + 8) * 4
	if mask[8*2+1]&128 != 0 || pixels[offset+2] != 230 || pixels[offset+3] != 255 {
		t.Fatal("center must be opaque red")
	}
}

func TestBadgeRejectsMissingWindow(t *testing.T) {
	if err := setProbeBadge(0, true); err == nil {
		t.Fatal("missing HWND accepted")
	}
}

func TestBadgeDPIAndMaskAlignment(t *testing.T) {
	for dpi, size := range map[uintptr]int{0: 16, 96: 16, 120: 20, 144: 24, 192: 32, 288: 48} {
		if got := badgeSizeForDPI(dpi); got != size {
			t.Fatalf("dpi=%d size=%d want=%d", dpi, got, size)
		}
		mask, pixels := probeBadgePixelsAt(size)
		stride := ((size + 15) / 16) * 2
		if len(mask) != stride*size || len(pixels) != size*size*4 {
			t.Fatalf("dpi=%d invalid buffers", dpi)
		}
		for y := range size {
			for x := range size {
				opaque := pixels[(y*size+x)*4+3] != 0
				masked := mask[y*stride+x/8]&(1<<uint(7-x%8)) != 0
				if opaque == masked {
					t.Fatalf("dpi=%d mask mismatch at %d,%d", dpi, x, y)
				}
			}
		}
	}
}
