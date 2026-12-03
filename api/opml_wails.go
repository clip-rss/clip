//go:build !mygo_nowebview

package api

import (
	"errors"
	"github.com/clip-rss/clip/internal/i18n"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func legacyOPMLSaveDialog(language string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New(i18n.T(language, "app.unavailable"))
	}
	return app.Dialog.SaveFile().SetMessage(i18n.T(language, "opml.export")).SetFilename("clip-feeds.opml").AddFilter(i18n.T(language, "opml.fileFilter"), "*.opml").PromptForSingleSelection()
}

// defaultOPMLSaveDialog keeps the legacy Wails dialog for the retained entry.
func defaultOPMLSaveDialog(language string) (string, error) {
	return legacyOPMLSaveDialog(language)
}
