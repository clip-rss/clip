package main

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func settingsSegmentTester(v *runtimeView, themeName string) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		theme := shellTheme(themeName, false)
		v.applyWindowPreferences(c, &theme)
		ui.Column(c).Fill().Padding(20).Children(func() { v.settingsTabs(c) })
	}, 1200, 120)
}

// Sample below the text to locate the painted capsule independently of the
// radio's bounds, which must switch immediately even while the capsule moves.
func settingsSelectionCenter(t *testing.T, tt *ui.Tester, v *runtimeView, themeName string) float32 {
	t.Helper()
	group, ok := tt.AccessByRole(ui.RoleRadioGroup, v.text("settings.title"))
	if !ok {
		t.Fatal("settings tabs missing")
	}
	general, _ := tt.AccessByRole(ui.RoleRadio, v.text("settings.tabs.general"))
	theme := shellTheme(themeName, false)
	track := theme.Surface
	y := int(general.Bounds.Y + general.Bounds.H - 3)
	first, last := -1, -1
	// Stay below descenders and inside the track's rounded border, where the
	// selected capsule changes the otherwise uniform surface.
	radius := float64(group.Bounds.H / 2)
	dy := float64(y) + 0.5 - float64(group.Bounds.Y+group.Bounds.H/2)
	inset := float32(radius-math.Sqrt(max(0, radius*radius-dy*dy))) + 2
	for x := int(group.Bounds.X + inset); x < int(group.Bounds.X+group.Bounds.W-inset); x++ {
		pixel := tt.Image().RGBAAt(x, y)
		// Detect both refracted glass and the contrasting opaque face.
		if math.Abs(float64(pixel.R)-float64(track.R)) > 2 || math.Abs(float64(pixel.G)-float64(track.G)) > 2 || math.Abs(float64(pixel.B)-float64(track.B)) > 2 {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	if first < 0 {
		t.Fatal("selected capsule is not painted")
	}
	return float32(first+last+1) / 2
}

func TestSettingsSegmentSelectionSlidesAndRetargets(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, language := range []string{"zh", "zh-TW", "en"} {
			for _, theme := range []string{"light", "dark"} {
				t.Run(fmt.Sprintf("glass=%t/%s/%s", enabled, language, theme), func(t *testing.T) {
					v := &runtimeView{settings: store.Settings{Language: language, LiquidGlass: enabled}}
					tt := settingsSegmentTester(v, theme)
					start := settingsSelectionCenter(t, tt, v, theme)
					label := v.text("settings.tabs.about")
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
					tt.Move(0, 0)
					selected, ok := tt.AccessByRole(ui.RoleRadio, label)
					if !ok || !selected.Checked || v.settingsPage.tab != "about" || !tt.Focused(label) {
						t.Fatal("selection and keyboard focus did not update immediately")
					}
					end := selected.Bounds.X + selected.Bounds.W/2
					if got := settingsSelectionCenter(t, tt, v, theme); math.Abs(float64(got-start)) > 1 {
						t.Fatalf("capsule jumped from %.1f to %.1f", start, got)
					}
					tt.Advance(60 * time.Millisecond)
					tt.Frame()
					middle := settingsSelectionCenter(t, tt, v, theme)
					if middle <= start+1 || middle >= end-1 {
						t.Fatalf("capsule did not slide between %.1f and %.1f: %.1f", start, end, middle)
					}
					// Reverse the animation with the keyboard before it finishes.
					tt.Key(0, ui.KeyHome)
					if v.settingsPage.tab != "general" {
						t.Fatal("Home did not select the first settings tab")
					}
					if got := settingsSelectionCenter(t, tt, v, theme); math.Abs(float64(got-middle)) > 1 {
						t.Fatalf("retargeting jumped from %.1f to %.1f", middle, got)
					}
					tt.Advance(220 * time.Millisecond)
					if got := settingsSelectionCenter(t, tt, v, theme); math.Abs(float64(got-start)) > 1 {
						t.Fatalf("capsule did not settle on general: %.1f, want %.1f", got, start)
					}
				})
			}
		}
	}
}

func TestSettingsSegmentReducedMotionSelectsImmediately(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, system := range []bool{false, true} {
			t.Run(fmt.Sprintf("glass=%t/system=%t", enabled, system), func(t *testing.T) {
				v := &runtimeView{settings: store.Settings{Language: "en", ReduceMotion: !system, LiquidGlass: enabled}}
				tt := settingsSegmentTester(v, "light")
				tt.SetPreferences(ui.Preferences{ReduceMotion: system, TextScale: 1})
				if err := tt.Click(v.text("settings.tabs.about")); err != nil {
					t.Fatal(err)
				}
				tt.Move(0, 0)
				tt.Frame()
				selected, _ := tt.AccessByRole(ui.RoleRadio, v.text("settings.tabs.about"))
				want := selected.Bounds.X + selected.Bounds.W/2
				got := settingsSelectionCenter(t, tt, v, "light")
				if math.Abs(float64(got-want)) > 2 {
					t.Fatalf("reduced motion still slides: %.1f, want %.1f", got, want)
				}
				tt.Advance(220 * time.Millisecond)
				if settled := settingsSelectionCenter(t, tt, v, "light"); settled != got {
					t.Fatalf("reduced motion changed the capsule after selection: %.1f to %.1f", got, settled)
				}
			})
		}
	}
}

func TestSettingsSegmentOpaqueSelectionRemainsVisible(t *testing.T) {
	for _, name := range []string{"light", "dark"} {
		for _, system := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/system=%t", name, system), func(t *testing.T) {
				v := &runtimeView{settings: store.Settings{Language: "en", LiquidGlass: system}}
				tt := settingsSegmentTester(v, name)
				tt.SetPreferences(ui.Preferences{ReduceTransparency: system, TextScale: 1})
				tt.Frame()
				theme := shellTheme(name, false)
				for _, tab := range []string{"general", "about"} {
					label := v.text("settings.tabs." + tab)
					if err := tt.Click(label); err != nil {
						t.Fatal(err)
					}
					tt.Move(0, 0)
					tt.Advance(220 * time.Millisecond)
					selected, ok := tt.AccessByRole(ui.RoleRadio, label)
					if !ok || !selected.Checked {
						t.Fatal("settings selection did not update")
					}
					pixel := tt.Image().RGBAAt(int(selected.Bounds.X+selected.Bounds.W/2), int(selected.Bounds.Y+selected.Bounds.H-4))
					difference := max(math.Abs(float64(pixel.R)-float64(theme.Surface.R)), math.Abs(float64(pixel.G)-float64(theme.Surface.G)), math.Abs(float64(pixel.B)-float64(theme.Surface.B)))
					if difference < 10 {
						t.Fatalf("selected capsule blends into the track: pixel=%v track=%v", pixel, theme.Surface)
					}
				}
			})
		}
	}
}

func TestSettingsSegmentOpaqueReviewImages(t *testing.T) {
	directory := os.Getenv("CLIP_SETTINGS_SEGMENT_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_SETTINGS_SEGMENT_IMAGES to render opaque settings sliders")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, theme := range []string{"light", "dark"} {
			v := &runtimeView{settings: store.Settings{Language: language}}
			tt := settingsSegmentTester(v, theme)
			file, err := os.Create(filepath.Join(directory, language+"-"+theme+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(file, tt.Image())
			closeErr := file.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("settings slider preview: %v %v", err, closeErr)
			}
		}
	}
}
