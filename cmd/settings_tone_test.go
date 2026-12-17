package main

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestSettingsToneButtonsUseThemeColors checks that the settings pages fill
// their main actions with the theme's accent color and paint destructive
// actions in the danger color, rather than the regular surface button. It
// covers the solid fallback face, where the pixel is the theme token itself.
func TestSettingsToneButtonsUseThemeColors(t *testing.T) {
	v, _ := actionFixture(t)
	v.settings.Language, v.settings.Theme, v.settings.LiquidGlass = "en", "light", false
	v.showSettingsMessage = func(mygo.MessageOptions) (mygo.MessageResult, error) { return mygo.MessageResult{}, nil }
	theme := shellTheme("light", false)
	for _, test := range []struct {
		tab, key string
		filled   bool
		tone     ui.Color
	}{
		{"proxy", "settings.proxy.save", true, theme.Accent},
		{"ai", "settings.ai.save", true, theme.Accent},
		{"ai", "settings.ai.clear", false, theme.Danger},
		{"backup", "settings.backup.webdav.save", true, theme.Accent},
		{"backup", "settings.backup.webdav.clear", false, theme.Danger},
		{"backup", "settings.backup.opml.save", true, theme.Accent},
		{"data", "settings.data.clearCacheBtn", false, theme.Danger},
		{"data", "settings.data.restoreBtn", false, theme.Danger},
	} {
		t.Run(test.key, func(t *testing.T) {
			v.settingsPage.tab = test.tab
			// Clear-cache stays disabled until there is a read item to clear.
			v.settingsPage.cache.CacheCount = 1
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(&theme)
				ui.Box(c).Fill().Background(theme.Background).Children(func() { v.nativeSettingsFields(c) })
			}, 900, 1400)
			info, ok := tt.AccessByRole(ui.RoleButton, v.text(test.key))
			if !ok {
				t.Fatalf("%s button missing", test.key)
			}
			if info.Disabled {
				t.Fatalf("%s button is disabled, cannot sample its face", test.key)
			}
			img := tt.Image()
			want := color.RGBA{test.tone.R, test.tone.G, test.tone.B, 255}
			// Sample near the left edge inside the rounded face, away from the label.
			px := img.RGBAAt(int(info.Bounds.X+6), int(info.Bounds.Y+info.Bounds.H/2))
			if test.filled {
				if px != want {
					t.Fatalf("%s face=%v, want %v", test.key, px, want)
				}
				return
			}
			// A danger button keeps the regular face and puts the danger color
			// on its label, so the face stays the theme surface and the button
			// box must reach the danger color.
			if face := img.RGBAAt(int(info.Bounds.X+6), int(info.Bounds.Y+info.Bounds.H/2)); face != (color.RGBA{theme.Surface.R, theme.Surface.G, theme.Surface.B, 255}) {
				t.Fatalf("%s face=%v, want the regular surface %v", test.key, face, theme.Surface)
			}
			nearest := 3 * 255.0
			for y := int(info.Bounds.Y); y < int(info.Bounds.Y+info.Bounds.H); y++ {
				for x := int(info.Bounds.X); x < int(info.Bounds.X+info.Bounds.W); x++ {
					nearest = min(nearest, colorDistance(img.RGBAAt(x, y), want))
				}
			}
			if nearest > 120 {
				t.Fatalf("%s label never reaches the danger color %v (nearest distance %.0f)", test.key, want, nearest)
			}
		})
	}
}

// TestSettingsToneButtonsAdoptGlass checks the tinted buttons keep the glass
// material when Liquid Glass is on and fall back to the solid fill when it is
// off, without changing their layout.
func TestSettingsToneButtonsAdoptGlass(t *testing.T) {
	for _, test := range []struct{ tab, key string }{
		{"proxy", "settings.proxy.save"},
		{"ai", "settings.ai.clear"},
		{"data", "settings.data.restoreBtn"},
	} {
		t.Run(test.key, func(t *testing.T) {
			v, _ := actionFixture(t)
			v.settings.Language, v.settings.Theme = "en", "light"
			v.settingsPage.tab = test.tab
			v.settings.LiquidGlass = true
			glass, reduced := settingsGlassTester(v, false), settingsGlassTester(v, true)
			v.settings.LiquidGlass = false
			solid := settingsGlassTester(v, false)
			assertSettingsGlassControl(t, v, glass, solid, reduced, settingsGlassProbe{ui.RoleButton, test.key}, true)
		})
	}
}
