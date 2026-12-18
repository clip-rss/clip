package main

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

// meanOver averages the pixels of img inside r.
func meanOver(img *image.RGBA, r image.Rectangle) [3]float64 {
	var sum [3]float64
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			sum[0] += float64(c.R)
			sum[1] += float64(c.G)
			sum[2] += float64(c.B)
			n++
		}
	}
	if n == 0 {
		return sum
	}
	for i := range sum {
		sum[i] /= float64(n)
	}
	return sum
}

// TestSettingsSidebarPagesShowLeadingIcons checks that every page paints its
// icon in the leading slot the label leaves, in the theme accent, and in the
// accent text color on the chosen row's accent fill.
func TestSettingsSidebarPagesShowLeadingIcons(t *testing.T) {
	v := &runtimeView{settings: store.Settings{Language: "en", Theme: "light", AccentColor: "purple"}}
	v.settingsPage.tab = "general"
	tt := ui.NewTester(func(c *ui.Context) {
		theme := v.shellTheme("light", false)
		v.applyWindowPreferences(c, &theme)
		ui.Column(c).Fill().Children(func() { v.settingsTabs(c) })
	}, 900, 600)
	theme := v.shellTheme("light", false)
	img := tt.Image()
	pages := []string{"general", "reading", "theme", "notification", "accessibility", "proxy", "backup", "data", "ai", "shortcuts", "about"}
	for _, page := range pages {
		item, ok := tt.AccessByRole(ui.RoleTreeItem, v.text("settings.tabs."+page))
		if !ok {
			t.Fatalf("tab %s missing", page)
		}
		b := item.Bounds
		bg, ink := theme.Surface, theme.Accent
		if page == v.settingsPage.tab {
			bg, ink = theme.Accent, theme.AccentText
		}
		// The row's right end holds nothing but the row background.
		px := img.RGBAAt(int(b.X+b.W-10), int(b.Y+b.H/2))
		if px.R != bg.R || px.G != bg.G || px.B != bg.B {
			t.Fatalf("%s row background is %v, want %v", page, px, bg)
		}
		left := b.X + theme.Space(2)
		top := b.Y + (b.H-settingsTabIconSize)/2
		slot := image.Rect(int(left), int(top), int(left+settingsTabIconSize), int(top+settingsTabIconSize))
		mean := meanOver(img, slot)
		if math.Abs(mean[0]-float64(bg.R))+math.Abs(mean[1]-float64(bg.G))+math.Abs(mean[2]-float64(bg.B)) < 20 {
			t.Errorf("%s paints no icon in its leading slot: mean %v over %v", page, mean, slot)
		}
		nearest := 3 * 255.0
		for y := slot.Min.Y; y < slot.Max.Y; y++ {
			for x := slot.Min.X; x < slot.Max.X; x++ {
				nearest = math.Min(nearest, colorDistance(img.RGBAAt(x, y), color.RGBA{R: ink.R, G: ink.G, B: ink.B, A: 255}))
			}
		}
		if nearest > 120 {
			t.Errorf("%s icon does not reach its ink color %v (nearest distance %.0f)", page, ink, nearest)
		}
	}
}

// TestSettingsSidebarAboutShowsNewTagWhenUpdateAvailable checks that the About
// tab paints the "NEW" tag after its label only while an update waits, and
// that no other page carries it.
func TestSettingsSidebarAboutShowsNewTagWhenUpdateAvailable(t *testing.T) {
	for _, available := range []bool{true, false} {
		name := "update waiting"
		if !available {
			name = "no update"
		}
		t.Run(name, func(t *testing.T) {
			v := &runtimeView{settings: store.Settings{Language: "en", Theme: "light", AccentColor: "purple"}}
			v.settingsPage.tab = "general"
			v.updater = &nativeUpdateController{updateAvailable: available}
			tt := ui.NewTester(func(c *ui.Context) {
				theme := v.shellTheme("light", false)
				v.applyWindowPreferences(c, &theme)
				ui.Column(c).Fill().Children(func() { v.settingsTabs(c) })
			}, 900, 600)
			theme := v.shellTheme("light", false)
			img := tt.Image()
			red := color.RGBA{R: theme.Danger.R, G: theme.Danger.G, B: theme.Danger.B, A: 255}
			count := func(page string) (n int, minX float32) {
				t.Helper()
				item, ok := tt.AccessByRole(ui.RoleTreeItem, v.text("settings.tabs."+page))
				if !ok {
					t.Fatalf("tab %s missing", page)
				}
				minX = item.Bounds.X + item.Bounds.W
				for y := int(item.Bounds.Y); y < int(item.Bounds.Y+item.Bounds.H); y++ {
					for x := int(item.Bounds.X); x < int(item.Bounds.X+item.Bounds.W); x++ {
						if colorDistance(img.RGBAAt(x, y), red) < 40 {
							n++
							minX = min(minX, float32(x))
						}
					}
				}
				return n, minX
			}
			if n, _ := count("general"); n != 0 {
				t.Fatalf("a page without an update paints the tag: %d red pixels", n)
			}
			n, minX := count("about")
			if !available {
				if n != 0 {
					t.Fatalf("About paints the tag without an update: %d red pixels", n)
				}
				return
			}
			if n < 30 {
				t.Fatalf("About paints only %d red pixels for the tag", n)
			}
			item, _ := tt.AccessByRole(ui.RoleTreeItem, v.text("settings.tabs.about"))
			labelStart := item.Bounds.X + theme.Space(2) + settingsTabIconSize + theme.Space(2)
			if minX < labelStart+settingsTabIconSize {
				t.Fatalf("the tag starts at %.0f, before the label at %.0f", minX, labelStart)
			}
			// The tag's capitals sit in the middle of the pill rather than
			// low, as a line box centered by its descent alone would leave
			// them.
			pillMinX, pillMaxX, pillMinY, pillMaxY := 1<<30, -1, 1<<30, -1
			for y := int(item.Bounds.Y); y < int(item.Bounds.Y+item.Bounds.H); y++ {
				for x := int(item.Bounds.X); x < int(item.Bounds.X+item.Bounds.W); x++ {
					if colorDistance(img.RGBAAt(x, y), red) < 40 {
						pillMinX, pillMaxX = min(pillMinX, x), max(pillMaxX, x)
						pillMinY, pillMaxY = min(pillMinY, y), max(pillMaxY, y)
					}
				}
			}
			textMinY, textMaxY := 1<<30, -1
			for y := pillMinY + 2; y <= pillMaxY-2; y++ {
				for x := pillMinX + 4; x <= pillMaxX-4; x++ {
					if c := img.RGBAAt(x, y); c.R == 255 && c.G == 255 && c.B == 255 {
						textMinY, textMaxY = min(textMinY, y), max(textMaxY, y)
					}
				}
			}
			if textMaxY < 0 {
				t.Fatal("the tag shows no text")
			}
			pillCenter := float64(pillMinY+pillMaxY) / 2
			textCenter := float64(textMinY+textMaxY) / 2
			if math.Abs(pillCenter-textCenter) > 1 {
				t.Fatalf("the tag's text centers at %.1f in a pill centering at %.1f", textCenter, pillCenter)
			}
		})
	}
}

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
