package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo"
	nativei18n "github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

func TestNativeAppearancePreservesChineseLocaleRegion(t *testing.T) {
	originalLanguages := mygo.App.Languages()
	t.Cleanup(func() {
		mygo.App.SetLanguages(originalLanguages...)
	})
	v := &runtimeView{settings: store.DefaultSettings()}
	for _, test := range []struct{ language, locale string }{
		{"zh", "zh-CN"}, {"zh-TW", "zh-TW"}, {"en", "en"},
	} {
		v.settings.Language = test.language
		v.configureLocale()
		shown := nativei18n.Match([]string{i18n.Locale(test.language)}, mygo.App.Languages())
		if shown != test.locale {
			t.Fatalf("%s lost its text shaping locale: got %s, want %s", test.language, shown, test.locale)
		}
		if got := i18n.Text(shown, "settings.data.clearCache", nil); got != v.text("settings.data.clearCache") {
			t.Fatal("native locale no longer resolves the shared translation catalog")
		}
	}
}

func TestNativeSemanticPaletteMatchesRetainedCSS(t *testing.T) {
	source, err := os.ReadFile("../../frontend/src/Styles/global.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"light", "dark"} {
		t.Run(name, func(t *testing.T) {
			block := regexp.MustCompile(`(?s)\.theme-` + name + `\s*\{([^}]+)\}`).FindSubmatch(source)
			if len(block) != 2 {
				t.Fatal("retained theme missing")
			}
			tokens := map[string]string{}
			for _, match := range regexp.MustCompile(`--([a-z-]+):\s*(#[0-9a-fA-F]+)\s*;`).FindAllStringSubmatch(string(block[1]), -1) {
				tokens[match[1]] = strings.ToLower(match[2])
			}
			theme := shellTheme(name, false)
			for token, color := range map[string]ui.Color{
				"bg-primary": theme.Background, "bg-secondary": theme.Surface, "bg-tertiary": theme.SurfaceHover,
				"text-primary": theme.Text, "text-secondary": theme.TextMuted, "accent": theme.Accent,
				"border": theme.Border, "danger": theme.Danger, "warning": theme.Warning, "success": theme.Success,
				"star": articleStarColor(&theme),
			} {
				if colorHex(color) != tokens[token] {
					t.Errorf("%s native=%s retained=%s", token, colorHex(color), tokens[token])
				}
			}
			if theme.Radius != 8 || theme.AccentText != ui.Hex("#ffffff") {
				t.Fatal("button radius or primary foreground differs from retained controls")
			}
		})
	}
}

func TestAccentColorChoiceMatchesPaletteAndFallback(t *testing.T) {
	if got := colorHex(accentColors("blue", false)); got != "#2563eb" {
		t.Fatalf("default accent changed: %s", got)
	}
	for _, choice := range accentPalette {
		for _, appearance := range []struct {
			name string
			dark bool
		}{{"light", false}, {"dark", true}} {
			want := choice.light
			if appearance.dark {
				want = choice.dark
			}
			theme := shellThemeAccent(appearance.name, appearance.dark, choice.id)
			if colorHex(theme.Accent) != want || colorHex(theme.Focus) != want {
				t.Fatalf("%s/%s accent=%s focus=%s, want %s", choice.id, appearance.name, colorHex(theme.Accent), colorHex(theme.Focus), want)
			}
			if theme.Selection != theme.Accent.Alpha(0.25) {
				t.Fatalf("%s/%s selection does not follow the accent", choice.id, appearance.name)
			}
		}
	}
	if got := colorHex(accentColors("magenta", false)); got != "#2563eb" {
		t.Fatalf("unknown accent %s did not fall back to blue", got)
	}
	for _, value := range []string{"", "magenta", "pink"} {
		settings := store.DefaultSettings()
		settings.AccentColor = value
		want := value
		if want == "" || want == "magenta" {
			want = "blue"
		}
		if got := normalizeAppearanceSettings(settings); got.AccentColor != want {
			t.Fatalf("accent %q normalized to %q, want %q", value, got.AccentColor, want)
		}
	}
}

func TestShellThemePreferences(t *testing.T) {
	for _, test := range []struct {
		preference string
		systemDark bool
		dark       bool
		background string
	}{
		{"light", true, false, "#ffffff"},
		{"dark", false, true, "#1e1e1e"},
		{"system", true, true, "#1e1e1e"},
		{"system", false, false, "#ffffff"},
		{"sepia", true, true, "#1e1e1e"},
		{"sepia", false, false, "#ffffff"},
		{"unknown", true, true, "#1e1e1e"},
	} {
		t.Run(test.preference+test.background, func(t *testing.T) {
			theme := shellTheme(test.preference, test.systemDark)
			if theme.Dark != test.dark || colorHex(theme.Background) != test.background {
				t.Fatalf("unexpected theme: dark=%t background=%s", theme.Dark, colorHex(theme.Background))
			}
			// Exercise the theme through the same native renderer as the window.
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(&theme)
				ui.Column(c).Fill().Background(c.Theme().Background).Children(func() {
					ui.Button(c, "Theme preview")
				})
			}, 800, 600)
			tt.Frame()
			if _, ok := tt.Find("Theme preview"); !ok {
				t.Fatal("theme did not render")
			}
		})
	}
}

func TestNativeAppearanceMigratesRemovedPreferences(t *testing.T) {
	v, _ := actionFixture(t)
	legacy := v.settings
	legacy.Theme, legacy.ReaderBackground, legacy.FocusBackground = "sepia", "sepia", "sepia"
	legacy.ReaderFontFamily, legacy.FocusFontSize, legacy.ProxyHost, legacy.ProxyPort = "serif", 22, "localhost", 7890
	if err := v.services.Store.UpdateSettings(legacy); err != nil {
		t.Fatal(err)
	}
	want := legacy
	want.Theme, want.ReaderBackground, want.FocusBackground = "system", "default", "default"
	for range 2 {
		reopened, err := newRuntimeView(v.services)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := v.services.Store.GetSettings()
		if err != nil || reopened.settings != want || saved != want {
			t.Fatalf("removed preferences were not migrated independently: view=%+v saved=%+v err=%v", reopened.settings, saved, err)
		}
	}
	// A backup or another service may supply old preferences after startup.
	legacy.Language = "zh-TW"
	if err := v.services.Store.UpdateSettings(legacy); err != nil {
		t.Fatal(err)
	}
	v.updateAppearance(func(s *store.Settings) { s.ReaderFontSize = 20 })
	want.Language, want.ReaderFontSize = "zh-TW", 20
	saved, err := v.services.Store.GetSettings()
	if err != nil || v.settings != want || saved != want {
		t.Fatalf("settings update restored removed preferences or lost concurrent changes: view=%+v saved=%+v err=%v", v.settings, saved, err)
	}
}

func TestNativeFocusWidthFallsBackForUnsetAndInvalidValues(t *testing.T) {
	for _, value := range []string{"", "invalid", "640", "800", "full"} {
		settings := store.DefaultSettings()
		settings.ReaderWidth, settings.FocusWidth = "full", value
		got := normalizeAppearanceSettings(settings)
		want := value
		if want == "" || want == "invalid" {
			want = "800"
		}
		if got.FocusWidth != want || got.ReaderWidth != "full" {
			t.Fatalf("focus width=%q normalized incorrectly: %+v", value, got)
		}
	}
}

func TestNativeThemeAndBackgroundSelectorsExcludeRemovedOption(t *testing.T) {
	v, _ := actionFixture(t)
	v.settingsPage.tab = "theme"
	tt := ui.NewTester(v.nativeSettingsFields, 640, 600)
	control, ok := tt.AccessByRole(ui.RoleMenuButton, v.text("settings.theme.theme"))
	if !ok {
		t.Fatal("theme selector missing")
	}
	tt.ClickAt(control.Bounds.X+control.Bounds.W/2, control.Bounds.Y+control.Bounds.H/2)
	if slices.Contains(tt.Menu(), v.text("theme.sepia")) {
		t.Fatal("removed application theme is still offered")
	}
	if err := tt.ChooseMenuItem(v.text("theme.dark")); err != nil {
		t.Fatal(err)
	}
	if v.settings.Theme != "dark" {
		t.Fatal("theme selector did not save dark preference")
	}
	for _, focus := range []bool{false, true} {
		tt := ui.NewTester(func(c *ui.Context) { v.settingsReading(c, focus) }, 640, 1000)
		control, ok := tt.AccessByRole(ui.RoleMenuButton, v.text("reader.settings.background"))
		if !ok {
			t.Fatal("background selector missing")
		}
		tt.ClickAt(control.Bounds.X+control.Bounds.W/2, control.Bounds.Y+control.Bounds.H/2)
		if slices.Contains(tt.Menu(), v.text("reader.background.sepia")) {
			t.Fatalf("removed reading background is still offered, focus=%t", focus)
		}
		if err := tt.ChooseMenuItem(v.text("reader.background.light")); err != nil {
			t.Fatal(err)
		}
		background := v.settings.ReaderBackground
		if focus {
			background = v.settings.FocusBackground
		}
		if background != "light" {
			t.Fatalf("background selector did not save light preference, focus=%t", focus)
		}
	}
}
