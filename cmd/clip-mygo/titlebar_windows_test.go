//go:build windows

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// Exercise the actual native title-bar route, including its padding. A
// DragWindow element with Focusable/TabStop flags never reaches this route.
// Messages go only to the isolated process's own surface; no desktop input.
func TestNativeToolbarBlankDoubleClickMaximizesAndRestores(t *testing.T) {
	binary := os.Getenv("CLIP_NATIVE_SMOKE_BINARY")
	if binary == "" {
		t.Skip("set CLIP_NATIVE_SMOKE_BINARY to test the actual Windows title bar")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user32 := syscall.NewLazyDLL("user32.dll")
	post := user32.NewProc("PostMessageW")
	owner := user32.NewProc("GetWindowThreadProcessId")
	class := user32.NewProc("GetClassNameW")
	text := user32.NewProc("GetWindowTextW")
	zoomed := user32.NewProc("IsZoomed")
	awareness := user32.NewProc("SetThreadDpiAwarenessContext")
	previous, _, _ := awareness.Call(^uintptr(3))
	if previous != 0 {
		defer awareness.Call(previous)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	directory := t.TempDir()
	command := exec.CommandContext(ctx, binary, "-data-dir", directory)
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	var window, surface uintptr
	defer func() {
		if window != 0 {
			post.Call(window, 0x0010, 0, 0) // WM_CLOSE
		}
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("native close: %v\n%s", err, output.String())
			}
		case <-time.After(5 * time.Second):
			cancel()
			<-done
			t.Error("native window failed to close")
		}
	}()
	wait := func(check func() bool) bool {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if check() {
				return true
			}
			time.Sleep(25 * time.Millisecond)
		}
		return false
	}
	callback := syscall.NewCallback(func(handle, _ uintptr) uintptr {
		var pid uint32
		owner.Call(handle, uintptr(unsafe.Pointer(&pid)))
		if pid != uint32(command.Process.Pid) {
			return 1
		}
		var name [128]uint16
		text.Call(handle, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		if syscall.UTF16ToString(name[:]) == "Clip" {
			window = handle
			return 0
		}
		return 1
	})
	if !wait(func() bool { user32.NewProc("EnumWindows").Call(callback, 0); return window != 0 }) {
		t.Fatal("native Clip window not found")
	}
	child := syscall.NewCallback(func(handle, _ uintptr) uintptr {
		var name [128]uint16
		class.Call(handle, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		if syscall.UTF16ToString(name[:]) == "MyGoSurface" {
			surface = handle
			return 0
		}
		return 1
	})
	if !wait(func() bool {
		user32.NewProc("EnumChildWindows").Call(window, child, 0)
		logs, _ := filepath.Glob(filepath.Join(directory, "logs", "*"))
		for _, path := range logs {
			data, _ := os.ReadFile(path)
			if surface != 0 && strings.Contains(string(data), "native shell ready") {
				return true
			}
		}
		return false
	}) {
		t.Fatal("native surface not ready")
	}
	dpi, _, _ := user32.NewProc("GetDpiForWindow").Call(window)
	if dpi == 0 {
		t.Fatal("missing native window DPI")
	}
	doubleClick := func(x, y int) {
		px, py := (x*int(dpi)+48)/96, (y*int(dpi)+48)/96
		point := uintptr(uint32(uint16(px)) | uint32(uint16(py))<<16)
		post.Call(surface, 0x0201, 1, point) // first pointer press
		// End the system's first-press move loop without moving desktop input.
		post.Call(window, 0x001f, 0, 0)      // WM_CANCELMODE
		post.Call(surface, 0x0202, 0, point) // WM_LBUTTONUP
		post.Call(surface, 0x0203, 1, point) // second pointer press
		post.Call(surface, 0x0202, 0, point)
	}
	for _, y := range []int{24, 4, 44} {
		doubleClick(500, y)
		if !wait(func() bool { value, _, _ := zoomed.Call(window); return value != 0 }) {
			t.Fatalf("blank toolbar at y=%d did not reach native title-bar maximize", y)
		}
		time.Sleep(600 * time.Millisecond) // start a distinct double-click sequence
		doubleClick(500, y)
		if !wait(func() bool { value, _, _ := zoomed.Call(window); return value == 0 }) {
			t.Fatalf("blank toolbar at y=%d did not restore native window", y)
		}
		time.Sleep(600 * time.Millisecond)
	}
	// A text input remains interactive, rather than becoming a drag handle.
	doubleClick(110, 24)
	time.Sleep(150 * time.Millisecond)
	if value, _, _ := zoomed.Call(window); value != 0 {
		t.Fatal("double-clicking search incorrectly maximized the window")
	}
	t.Logf("native title-bar blank and padding double-clicks passed at %d DPI; search remained interactive", dpi)
}
