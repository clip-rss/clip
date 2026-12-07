package api

import (
	"errors"

	"github.com/clip-rss/clip/internal/i18n"
)

// The default constructors keep one signature for shared call sites and fail
// clearly when no platform is injected. The application entry supplies its own
// implementations through ServicePlatforms.

func defaultFontPlatform() FontPlatform {
	return FontPlatform{OpenDirectory: func(string) error {
		return errors.New("fonts: directory adapter unavailable in native builds")
	}}
}

func defaultOPMLSaveDialog(language string) (string, error) {
	return "", errors.New(i18n.T(language, "app.unavailable"))
}

type nativeDefaultSettingsPlatform struct{}

func (nativeDefaultSettingsPlatform) BackupDestination(language string) (string, error) {
	return "", errors.New(i18n.T(language, "app.unavailable"))
}
func (nativeDefaultSettingsPlatform) RestoreSource(language string) (string, error) {
	return "", errors.New(i18n.T(language, "app.unavailable"))
}
func (nativeDefaultSettingsPlatform) Emit(string, any) {}

func defaultSettingsPlatform() SettingsPlatform {
	return nativeDefaultSettingsPlatform{}
}

type nativeDefaultSystemPlatform struct{}

func (nativeDefaultSystemPlatform) OpenDirectory(string) error {
	return errors.New("system: directory adapter unavailable in native builds")
}
func (nativeDefaultSystemPlatform) SaveImage(language, _ string) (string, error) {
	return "", errors.New(i18n.T(language, "app.unavailable"))
}

func defaultSystemPlatform() SystemPlatform {
	return nativeDefaultSystemPlatform{}
}
