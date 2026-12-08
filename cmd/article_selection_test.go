package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestArticleSelectionAndHoverUseListSurface(t *testing.T) {
	for _, themeName := range []string{"light", "dark"} {
		for _, reduce := range []bool{false, true} {
			for _, selected := range []bool{false, true} {
				for _, hovered := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/reduce=%t/selected=%t/hover=%t", themeName, reduce, selected, hovered), func(t *testing.T) {
						theme := shellTheme(themeName, false)
						v := &runtimeView{settings: store.Settings{Language: "en"}, items: []store.Item{{ID: 1, Title: "Selection fixture"}}}
						if selected {
							v.selected = &v.items[0]
						}
						tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(&theme); v.articleList(c) }, 340, 300)
						tt.SetPreferences(ui.Preferences{ReduceMotion: reduce, TextScale: 1})
						row, ok := tt.AccessByRole(ui.RoleButton, "Selection fixture")
						if !ok || row.Checked != selected {
							t.Fatal("selection accessibility lost")
						}
						if hovered {
							tt.Move(row.Bounds.X+20, row.Bounds.Y+60)
						} else {
							tt.Move(10, 280)
						}
						tt.Advance(150 * time.Millisecond)
						want := theme.Surface
						if selected {
							opacity := float32(0.05)
							if hovered {
								opacity = 0.08
							}
							want = theme.Surface.Mix(theme.Accent, opacity)
						} else if hovered {
							want = theme.SurfaceHover
						}
						pixel := tt.Image().RGBAAt(8, int(row.Bounds.Y+70))
						if pixel.R != want.R || pixel.G != want.G || pixel.B != want.B {
							t.Fatalf("row background=%v, want=%v", pixel, want)
						}
					})
				}
			}
		}
	}
}
