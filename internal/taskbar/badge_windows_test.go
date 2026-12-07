//go:build windows

package taskbar

import (
	"runtime"
	"testing"

	ole "github.com/go-ole/go-ole"
)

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
	// The dot must reach the outer ring, leaving only a one-pixel rim.
	rim := mask[7*2+0]&(1<<uint(7-1)) != 0
	offset = (7*16 + 1) * 4
	if rim || pixels[offset+3] != 255 {
		t.Fatal("dot must extend to the outer ring")
	}
}

func TestBadgeRejectsMissingWindow(t *testing.T) {
	if err := Set(0, true); err == nil {
		t.Fatal("missing HWND accepted")
	}
}

// A thread that another component already initialized as MTA must be reusable
// instead of failing with RPC_E_CHANGED_MODE.
func TestBadgeReusesForeignApartment(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := badgeOle32.NewProc("CoInitializeEx").Call(0, 0) // COINIT_MULTITHREADED
	code := int32(hr)
	if code < 0 && code != rpcEChangedMode {
		t.Skipf("CoInitializeEx(MTA): 0x%x", uint32(hr))
	}
	if code >= 0 {
		defer ole.CoUninitialize()
	}
	release, err := initializeCOM()
	if err != nil {
		t.Fatalf("initializeCOM on foreign apartment: %v", err)
	}
	release()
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
