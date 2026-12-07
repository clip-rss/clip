//go:build windows

package taskbar

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	ole "github.com/go-ole/go-ole"
)

var (
	badgeUser32 = syscall.NewLazyDLL("user32.dll")
	badgeOle32  = syscall.NewLazyDLL("ole32.dll")
)

const (
	coinitApartmentThreaded = 0x2
	sFalse                  = 1
	rpcEChangedMode         = -2147417850 // 0x80010106 as a signed HRESULT
)

// initializeCOM prepares the current thread for COM. Go reuses OS threads, and
// another library may already have initialized one as MTA (go-toast does), so a
// plain CoInitializeEx(STA) can fail with RPC_E_CHANGED_MODE. The shell's
// taskbar object works from either apartment, so reuse a foreign apartment
// instead of surfacing that as an error.
func initializeCOM() (release func(), err error) {
	hr, _, _ := badgeOle32.NewProc("CoInitializeEx").Call(0, uintptr(coinitApartmentThreaded))
	switch int32(hr) {
	case 0, sFalse:
		return ole.CoUninitialize, nil
	case rpcEChangedMode:
		return func() {}, nil
	default:
		return nil, fmt.Errorf("CoInitializeEx: 0x%x", uint32(hr))
	}
}

// Every call owns its COM apartment and icon; the shell copies the icon.
// A dedicated goroutine avoids inheriting the GUI thread's apartment mode.
func Set(hwnd uintptr, show bool) error {
	result := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		result <- setBadgeOnThread(hwnd, show)
	}()
	return <-result
}

func setBadgeOnThread(hwnd uintptr, show bool) error {
	if hwnd == 0 {
		return fmt.Errorf("window has no HWND")
	}
	releaseCOM, err := initializeCOM()
	if err != nil {
		return err
	}
	defer releaseCOM()
	clsid := ole.NewGUID("{56FDF344-FD6D-11D0-958A-006097C9A090}")
	iid := ole.NewGUID("{EA1AFB91-9E28-4B86-90E9-9E9F8A5EEFAF}")
	taskbar, err := ole.CreateInstance(clsid, iid)
	if err != nil {
		return err
	}
	defer taskbar.Release()
	vtable := (*[21]uintptr)(unsafe.Pointer(taskbar.RawVTable))
	hr, _, _ := syscall.SyscallN(vtable[3], uintptr(unsafe.Pointer(taskbar)))
	if int32(hr) < 0 {
		return fmt.Errorf("ITaskbarList3.HrInit: 0x%x", hr)
	}
	var icon uintptr
	if show {
		dpi := uintptr(96)
		getDPI := badgeUser32.NewProc("GetDpiForWindow")
		if getDPI.Find() == nil {
			if value, _, _ := getDPI.Call(hwnd); value != 0 {
				dpi = value
			}
		}
		size := badgeSizeForDPI(dpi)
		mask, pixels := probeBadgePixelsAt(size)
		icon, _, err = badgeUser32.NewProc("CreateIcon").Call(0, uintptr(size), uintptr(size), 1, 32, uintptr(unsafe.Pointer(&mask[0])), uintptr(unsafe.Pointer(&pixels[0])))
		runtime.KeepAlive(mask)
		runtime.KeepAlive(pixels)
		if icon == 0 {
			return fmt.Errorf("CreateIcon: %v", err)
		}
		defer badgeUser32.NewProc("DestroyIcon").Call(icon)
	}
	description, _ := syscall.UTF16PtrFromString("Clip unread articles")
	hr, _, _ = syscall.SyscallN(vtable[18], uintptr(unsafe.Pointer(taskbar)), hwnd, icon, uintptr(unsafe.Pointer(description)))
	runtime.KeepAlive(description)
	if int32(hr) < 0 {
		return fmt.Errorf("SetOverlayIcon: 0x%x", hr)
	}
	return nil
}

func probeBadgePixels() ([]byte, []byte) {
	return probeBadgePixelsAt(16)
}

func badgeSizeForDPI(dpi uintptr) int {
	if dpi == 0 {
		dpi = 96
	}
	return max(16, min(128, int((dpi*16+48)/96)))
}

func probeBadgePixelsAt(size int) ([]byte, []byte) {
	// CreateIcon's monochrome mask rows are aligned to 16 bits.
	stride := ((size + 15) / 16) * 2
	mask := make([]byte, stride*size)
	pixels := make([]byte, size*size*4)
	for i := range mask {
		mask[i] = 255
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := 2*x-(size-1), 2*y-(size-1)
			// A 14/16 dot: large enough to read at the taskbar's 16 DIP
			// overlay slot while keeping a one-pixel rim.
			if (dx*dx+dy*dy)*256 <= 196*size*size {
				mask[y*stride+x/8] &= ^byte(1 << uint(7-x%8))
				offset := (y*size + x) * 4
				pixels[offset], pixels[offset+1], pixels[offset+2], pixels[offset+3] = 40, 40, 230, 255
			}
		}
	}
	return mask, pixels
}
