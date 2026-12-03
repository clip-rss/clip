//go:build !mygo_nowebview

package api

import (
	"errors"
	"github.com/clip-rss/clip/internal/i18n"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type legacySettingsPlatform struct{}

func (legacySettingsPlatform) BackupDestination(language string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New(i18n.T(language, "app.unavailable"))
	}
	return app.Dialog.SaveFile().SetMessage(i18n.T(language, "database.backup")).SetFilename("clip-backup.db").AddFilter(i18n.T(language, "database.fileFilter"), "*.db").PromptForSingleSelection()
}
func (legacySettingsPlatform) RestoreSource(language string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New(i18n.T(language, "app.unavailable"))
	}
	return app.Dialog.OpenFile().SetTitle(i18n.T(language, "database.restore")).AddFilter(i18n.T(language, "database.fileFilter"), "*.db").CanChooseFiles(true).PromptForSingleSelection()
}
func (legacySettingsPlatform) Emit(name string, data any) {
	if app := application.Get(); app != nil {
		app.Event.Emit(name, data)
	}
}

// defaultSettingsPlatform keeps the legacy Wails dialogs for the retained entry.
func defaultSettingsPlatform() SettingsPlatform {
	return legacySettingsPlatform{}
}
