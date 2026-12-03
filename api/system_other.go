//go:build !windows && !mygo_nowebview

package api

import "github.com/wailsapp/wails/v3/pkg/application"

// SetTheme 在非 Windows 平台上是空操作。
//
// macOS 使用隐藏式标题栏（MacTitleBarHiddenInset），无需切换原生主题。
func ConfigureLegacySystemWindow(s *SystemService, window application.Window) {
	ConfigureSystemTheme(s, nil)
}
