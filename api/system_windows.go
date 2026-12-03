//go:build windows && !mygo_nowebview

package api

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// SetTheme 将原生窗口标题栏切换为指定的主题。
//
// mode 的值：
//   - "dark"  — 暗色主题
//   - 其它值  — 亮色主题（默认）
func ConfigureLegacySystemWindow(s *SystemService, window application.Window) {
	ConfigureSystemTheme(s, func(mode string) {
		if window != nil {
			w32.SetTheme(uintptr(window.NativeWindow()), mode == "dark")
		}
	})
}
