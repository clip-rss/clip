package main

import (
	"testing"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

// TestSettingsSidebarSelectionFollowsThemeAccent keeps the chosen page in the
// theme's accent color, even though the sidebar has no keyboard focus: MyGo
// paints its chosen item gray then, which a settings window should not do.
func TestSettingsSidebarSelectionFollowsThemeAccent(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		t.Run(language, func(t *testing.T) {
			v := &runtimeView{settings: store.Settings{Language: language, Theme: "light", AccentColor: "purple"}}
			v.settingsPage.tab = "general"
			tt := ui.NewTester(func(c *ui.Context) {
				theme := v.shellTheme("light", false)
				v.applyWindowPreferences(c, &theme)
				ui.Column(c).Fill().Children(func() { v.settingsTabs(c) })
			}, 900, 600)
			accent := v.shellTheme("light", false).Accent
			check := func(tab string) {
				t.Helper()
				item, ok := tt.AccessByRole(ui.RoleTreeItem, v.text("settings.tabs."+tab))
				if !ok {
					t.Fatalf("tab %s missing", tab)
				}
				x, y := int(item.Bounds.X+item.Bounds.W-10), int(item.Bounds.Y+item.Bounds.H/2)
				pixel := tt.Image().RGBAAt(x, y)
				if pixel.R != accent.R || pixel.G != accent.G || pixel.B != accent.B {
					t.Fatalf("%s chosen row shows %v, want the accent %v", tab, pixel, accent)
				}
			}
			check("general")
			if err := tt.Click(v.text("settings.tabs.about")); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if v.settingsPage.tab != "about" {
				t.Fatal("click did not choose the page")
			}
			check("about")
			// The arrows keep choosing, and the accent follows them.
			tt.Key(0, ui.KeyUp)
			tt.Frame()
			if v.settingsPage.tab != "shortcuts" {
				t.Fatalf("up arrow chose %q", v.settingsPage.tab)
			}
			check("shortcuts")
		})
	}
}
