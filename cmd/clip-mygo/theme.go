package main

import (
	"fmt"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func colorHex(color ui.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", color.R, color.G, color.B)
}

func themePreference(preference string) string {
	switch preference {
	case "system", "light", "dark":
		return preference
	default:
		return "system"
	}
}

type accentChoice struct {
	id, light, dark string
}

// accentPalette keeps the default blue first so the common colors read as a
// separate group after it. Each entry provides a variant per appearance so
// contrast matches the retained semantic palette.
var accentPalette = []accentChoice{
	{"blue", "#2563eb", "#60a5fa"},
	{"red", "#dc2626", "#f87171"},
	{"orange", "#ea580c", "#fb923c"},
	{"yellow", "#b45309", "#fbbf24"},
	{"green", "#15803d", "#4ade80"},
	{"teal", "#0d9488", "#2dd4bf"},
	{"purple", "#7c3aed", "#a78bfa"},
	{"pink", "#db2777", "#f472b6"},
}

func accentPreference(preference string) string {
	for _, choice := range accentPalette {
		if choice.id == preference {
			return preference
		}
	}
	return "blue"
}

func accentColors(preference string, dark bool) ui.Color {
	preference = accentPreference(preference)
	for _, choice := range accentPalette {
		if choice.id == preference {
			if dark {
				return ui.Hex(choice.dark)
			}
			return ui.Hex(choice.light)
		}
	}
	return ui.Hex("#2563eb")
}

// Normalize unsupported preferences at the native entry boundary. The shared
// store still reads settings from the retained Wails application and backups.
func normalizeAppearanceSettings(settings store.Settings) store.Settings {
	settings.Theme = themePreference(settings.Theme)
	settings.AccentColor = accentPreference(settings.AccentColor)
	for _, background := range []*string{&settings.ReaderBackground, &settings.FocusBackground} {
		switch *background {
		case "default", "light", "dark":
		default:
			*background = "default"
		}
	}
	switch settings.FocusWidth {
	case "640", "800", "full":
	default:
		settings.FocusWidth = "800"
	}
	return settings
}

// shellTheme preserves Clip's existing semantic colors in native controls.
func shellTheme(preference string, systemDark bool) ui.Theme {
	return shellThemeAccent(preference, systemDark, "blue")
}

func shellThemeAccent(preference string, systemDark bool, accentID string) ui.Theme {
	preference = themePreference(preference)
	dark := preference == "dark" || preference == "system" && systemDark
	theme := *ui.LightTheme()
	background, surface, hover := "#ffffff", "#f3f4f6", "#e5e7eb"
	text, muted, border := "#111827", "#586372", "#e5e7eb"
	danger, warning, success := "#f5222d", "#fa8c16", "#15803d"
	if dark {
		theme = *ui.DarkTheme()
		background, surface, hover = "#1e1e1e", "#252526", "#333333"
		text, muted, border = "#e5e7eb", "#9ca3af", "#3a3a3c"
		danger, warning, success = "#f87171", "#fbbf24", "#4ade80"
	}
	accent := accentColors(accentID, dark)
	theme.Background, theme.Surface = ui.Hex(background), ui.Hex(surface)
	theme.SurfaceHover, theme.SurfacePressed = ui.Hex(hover), ui.Hex(border)
	theme.Text, theme.TextMuted = ui.Hex(text), ui.Hex(muted)
	theme.Accent, theme.Border = accent, ui.Hex(border)
	theme.AccentText = ui.Hex("#ffffff")
	theme.AccentHover, theme.AccentPressed = theme.Accent.Mix(theme.Text, 0.12), theme.Accent.Mix(theme.Text, 0.2)
	theme.Focus, theme.Selection = theme.Accent, theme.Accent.Alpha(0.25)
	theme.Danger, theme.Warning, theme.Success = ui.Hex(danger), ui.Hex(warning), ui.Hex(success)
	theme.Radius, theme.FontSize = 8, 14
	return theme
}

// shellTheme applies the persisted accent color to a window theme.
func (v *runtimeView) shellTheme(preference string, systemDark bool) ui.Theme {
	return shellThemeAccent(preference, systemDark, v.settings.AccentColor)
}

// The retained palette distinguishes saved stars from capacity warnings.
func articleStarColor(theme *ui.Theme) ui.Color {
	if theme.Dark {
		return ui.Hex("#fbbf24")
	}
	return ui.Hex("#d97706")
}
