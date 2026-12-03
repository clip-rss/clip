//go:build !mygo_nowebview

package api

import (
	"fmt"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func legacyFontEmit(name string, data any) {
	if app := application.Get(); app != nil {
		app.Event.Emit(name, data)
	}
}
func legacyFontOpenDirectory(path string) error {
	app := application.Get()
	if app == nil {
		return fmt.Errorf("fonts: app not initialized, cannot open directory")
	}
	return app.Browser.OpenFile(path)
}

// defaultFontPlatform keeps the legacy Wails behavior for the retained entry.
func defaultFontPlatform() FontPlatform {
	return FontPlatform{Emit: legacyFontEmit, OpenDirectory: legacyFontOpenDirectory}
}
