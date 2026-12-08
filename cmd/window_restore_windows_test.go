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

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
)

// This test changes only its own isolated application's native window. It
// uses real WM_SIZE/WM_CLOSE messages and restarts the executable, exercising
// the production resize listener and persistence rather than a test-only API.
func TestNativeWindowResizeAndRestart(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) { testNativeWindowResizeAndRestart(t, theme) })
	}
}

func testNativeWindowResizeAndRestart(t *testing.T, theme string) {
	binary := os.Getenv("CLIP_NATIVE_SMOKE_BINARY")
	if binary == "" {
		t.Skip("set CLIP_NATIVE_SMOKE_BINARY to test a real Windows window")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user32 := syscall.NewLazyDLL("user32.dll")
	awareness := user32.NewProc("SetThreadDpiAwarenessContext")
	previous, _, _ := awareness.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
	if previous != 0 {
		defer awareness.Call(previous)
	}
	enumerate := user32.NewProc("EnumWindows")
	owner := user32.NewProc("GetWindowThreadProcessId")
	visible := user32.NewProc("IsWindowVisible")
	dpiForWindow := user32.NewProc("GetDpiForWindow")
	getRect := user32.NewProc("GetWindowRect")
	setPosition := user32.NewProc("SetWindowPos")
	postMessage := user32.NewProc("PostMessageW")
	directory := t.TempDir()
	seed, err := store.NewWithPath(filepath.Join(directory, "clip.db"))
	if err != nil {
		t.Fatal(err)
	}
	settings, err := seed.GetSettings()
	if err == nil {
		settings.Theme = theme
		err = seed.UpdateSettings(settings)
	}
	seedCloseErr := seed.Close()
	if err != nil || seedCloseErr != nil {
		t.Fatalf("seed isolated theme: %v %v", err, seedCloseErr)
	}
	checkTitleTheme := func(window uintptr) {
		t.Helper()
		var dark int32
		hr, _, _ := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute").Call(window, 20, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
		if int32(hr) < 0 {
			t.Fatalf("read native title theme: HRESULT %#x", hr)
		}
		if (dark != 0) != (theme == "dark") {
			t.Fatalf("native title theme dark=%d, saved preference=%s", dark, theme)
		}
	}
	launch := func() (uintptr, func()) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		command := exec.CommandContext(ctx, binary, "-data-dir", directory)
		var output bytes.Buffer
		command.Stdout, command.Stderr = &output, &output
		if err := command.Start(); err != nil {
			cancel()
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- command.Wait() }()
		t.Cleanup(cancel)
		var handle uintptr
		callback := syscall.NewCallback(func(window, _ uintptr) uintptr {
			var pid uint32
			owner.Call(window, uintptr(unsafe.Pointer(&pid)))
			shown, _, _ := visible.Call(window)
			if pid == uint32(command.Process.Pid) && shown != 0 {
				handle = window
				return 0
			}
			return 1
		})
		deadline := time.Now().Add(15 * time.Second)
		for handle == 0 && time.Now().Before(deadline) {
			enumerate.Call(callback, 0)
			if handle == 0 {
				time.Sleep(30 * time.Millisecond)
			}
		}
		if handle == 0 {
			cancel()
			err := <-done
			t.Fatalf("native window missing: %v\n%s", err, output.String())
		}
		ready := func() bool {
			logs, _ := filepath.Glob(filepath.Join(directory, "logs", "*"))
			for _, path := range logs {
				data, _ := os.ReadFile(path)
				if strings.Contains(string(data), "native shell ready") {
					return true
				}
			}
			return false
		}
		for !ready() && time.Now().Before(deadline) {
			time.Sleep(30 * time.Millisecond)
		}
		if !ready() {
			cancel()
			<-done
			t.Fatal("window services and event listeners never became ready")
		}
		closeWindow := func() {
			t.Helper()
			postMessage.Call(handle, 0x0010, 0, 0) // WM_CLOSE
			select {
			case err := <-done:
				cancel()
				if err != nil {
					t.Fatalf("native close: %v\n%s", err, output.String())
				}
			case <-time.After(10 * time.Second):
				cancel()
				<-done
				t.Fatal("native window did not close normally")
			}
		}
		return handle, closeWindow
	}
	window, closeWindow := launch()
	checkTitleTheme(window)
	dpi, _, _ := dpiForWindow.Call(window)
	if dpi == 0 {
		t.Fatal("GetDpiForWindow returned no DPI")
	}
	toPixels := func(dips int) uintptr { return uintptr((dips*int(dpi) + 48) / 96) }
	wantedWidth, wantedHeight := toPixels(1090), toPixels(750)
	result, _, err := setPosition.Call(window, 0, 0, 0, wantedWidth, wantedHeight, 0x0002|0x0004|0x0010)
	if result == 0 {
		t.Fatalf("resize native window: %v", err)
	}
	type rectangle struct{ left, top, right, bottom int32 }
	checkSize := func(window uintptr) bool {
		var rect rectangle
		ok, _, _ := getRect.Call(window, uintptr(unsafe.Pointer(&rect)))
		return ok != 0 && rect.right-rect.left == int32(wantedWidth) && rect.bottom-rect.top == int32(wantedHeight)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !checkSize(window) && time.Now().Before(deadline) {
		time.Sleep(30 * time.Millisecond)
	}
	if !checkSize(window) {
		t.Fatal("OS did not apply requested native window dimensions")
	}
	// Let the native message loop dispatch WM_SIZE and commit SQLite state.
	time.Sleep(300 * time.Millisecond)
	closeWindow()
	st, err := store.NewWithPath(filepath.Join(directory, "clip.db"))
	if err != nil {
		t.Fatal(err)
	}
	var state clipruntime.UIState
	_, err = st.GetJSONSetting("native_ui_v1", &state)
	closeErr := st.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("read persisted UI state: %v %v", err, closeErr)
	}
	if width, height := state.WindowSize(); width != 1090 || height != 750 {
		t.Fatalf("native resize was not persisted: %+v", state)
	}
	window, closeWindow = launch()
	checkTitleTheme(window)
	if !checkSize(window) {
		closeWindow()
		t.Fatal("restarted window did not restore its actual OS size")
	}
	closeWindow()
	t.Logf("real native resize/WM_CLOSE/restart passed at %d DPI (%d%%), restored %dx%d DIPs", dpi, dpi*100/96, 1090, 750)
}
