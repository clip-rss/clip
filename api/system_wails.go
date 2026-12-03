//go:build !mygo_nowebview

package api

import (
	"errors"
	"github.com/clip-rss/clip/internal/i18n"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type legacySystemPlatform struct{}

func (legacySystemPlatform) OpenDirectory(path string) error {
	app := application.Get()
	if app == nil {
		return errors.New("app unavailable")
	}
	return app.Browser.OpenFile(path)
}
func (legacySystemPlatform) SaveImage(language, filename string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New(i18n.T(language, "app.unavailable"))
	}
	return app.Dialog.SaveFile().SetMessage(i18n.T(language, "image.save")).SetFilename(filename).AddFilter(i18n.T(language, "image.fileFilter"), "*.png;*.jpg;*.jpeg;*.gif;*.webp;*.svg;*.avif;*.bmp").PromptForSingleSelection()
}

// defaultSystemPlatform keeps the legacy Wails dialogs for the retained entry.
func defaultSystemPlatform() SystemPlatform {
	return legacySystemPlatform{}
}
