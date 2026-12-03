//go:build !windows

package main

import "fmt"

func setProbeBadge(hwnd uintptr, show bool) error {
	return fmt.Errorf("this probe tests Windows taskbar overlays only")
}
