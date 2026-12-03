package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

// The subscription title used to share the toolbar row with the window and
// action controls. It now sits in its own header directly above the tree,
// where the retained React layout puts it.
func TestSidebarTitleHeaderSitsAboveTreeNotInToolbar(t *testing.T) {
	v := &runtimeView{settings: store.Settings{Language: "en"}, feeds: []store.Feed{{ID: 1}, {ID: 2}, {ID: 3}}}
	tt := ui.NewTester(v.subscriptionSidebar, 320, 600)

	title := v.text("sidebar.title") + "(3)"
	header, ok := tt.Find(title)
	if !ok {
		t.Fatalf("sidebar title %q missing from rendered frame", title)
	}
	toolbar, ok := tt.Find(v.text("native.subscriptionToolbar"))
	if !ok {
		t.Fatal("sidebar toolbar missing from rendered frame")
	}
	scroll, ok := tt.Find(v.text("sidebar.title"))
	if !ok {
		t.Fatal("sidebar tree scroll area missing from rendered frame")
	}
	if header.Y < toolbar.Y+toolbar.H-0.5 {
		t.Fatalf("title still overlaps the toolbar: header %+v toolbar %+v", header, toolbar)
	}
	if header.Y+header.H > scroll.Y+0.5 {
		t.Fatalf("title is not above the tree: header %+v scroll %+v", header, scroll)
	}
	if header.X < scroll.X-0.5 || header.X+header.W > scroll.X+scroll.W+0.5 {
		t.Fatalf("title column is not aligned with the tree: header %+v scroll %+v", header, scroll)
	}
}

func TestSidebarToolbarAccentOnlyTintsAddButton(t *testing.T) {
	for _, glassEnabled := range []bool{true, false} {
		t.Run(fmt.Sprintf("glass=%t", glassEnabled), func(t *testing.T) {
			view := &runtimeView{settings: store.Settings{Language: "en", LiquidGlass: glassEnabled}}
			theme := shellThemeAccent("light", false, "blue")
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(&theme)
				view.sidebarToolbar(c)
			}, 260, 80)
			before := tt.Image()
			theme = shellThemeAccent("light", false, "red")
			tt.Frame()
			after := tt.Image()
			for _, control := range []struct {
				key    string
				role   ui.Role
				tinted bool
			}{
				{"sidebar.addMenu", ui.RoleMenuButton, true},
				{"sidebar.sort.title", ui.RoleMenuButton, false},
				{"native.toggleSidebar", ui.RoleButton, false},
			} {
				node, ok := tt.AccessByRole(control.role, view.text(control.key))
				if !ok {
					t.Fatalf("missing toolbar button %s", control.key)
				}
				bounds := node.Bounds
				x, y := int(bounds.X+bounds.W/2), int(bounds.Y+5)
				if changed := before.RGBAAt(x, y) != after.RGBAAt(x, y); changed != control.tinted {
					t.Errorf("%s changed with accent = %t, want %t", control.key, changed, control.tinted)
				}
			}
		})
	}
}

func TestSidebarProgressiveBlurTracksScrollAndHonorsTransparencyPreferences(t *testing.T) {
	for _, test := range []struct {
		name, theme                   string
		glass, reduce, contrast, blur bool
	}{
		{name: "light", theme: "light", glass: true, blur: true},
		{name: "dark", theme: "dark", glass: true, blur: true},
		{name: "glass-disabled", theme: "light"},
		{name: "reduce-transparency", theme: "light", glass: true, reduce: true},
		{name: "high-contrast", theme: "dark", glass: true, contrast: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			view := &runtimeView{settings: store.Settings{Language: "zh", LiquidGlass: test.glass}, refreshCurrent: func() {}}
			view.unread = map[int64]int{}
			topics := []string{"技术与设计", "每周阅读", "独立开发", "城市散步", "开源动态", "产品观察", "读书笔记", "摄影与生活"}
			for index := range 24 {
				id := int64(index + 1)
				view.feeds = append(view.feeds, store.Feed{ID: id, Title: fmt.Sprintf("%02d · %s", id, topics[index%len(topics)])})
				view.unread[id] = index % 7
				view.totalUnread += view.unread[id]
			}
			const width, height = 320, 420
			theme := shellTheme(test.theme, false)
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(&theme)
				ui.Box(c).Fill().Background(theme.Background).Children(func() { view.subscriptionSidebar(c) })
			}, width, height)
			tt.SetPreferences(ui.Preferences{ReduceTransparency: test.reduce, HighContrast: test.contrast, TextScale: 1})
			title := fmt.Sprintf("%s(%d)", view.text("sidebar.title"), len(view.feeds))
			header, hasHeader := tt.Find(title)
			toolbar, hasToolbar := tt.Find(view.text("native.subscriptionToolbar"))
			scroll, hasScroll := tt.Find(view.text("sidebar.title"))
			first, hasFirst := tt.Find(view.text("sidebar.allArticles"))
			if !hasHeader || !hasToolbar || !hasScroll || !hasFirst || header.Y < toolbar.Y+toolbar.H || first.Y < header.Y+header.H {
				t.Fatalf("unexpected initial layout: toolbar=%+v header=%+v first=%+v scroll=%+v", toolbar, header, first, scroll)
			}
			if test.blur != (scroll.Y < header.Y) {
				t.Fatalf("scroll viewport and overlay do not match blur=%t: header=%+v scroll=%+v", test.blur, header, scroll)
			}
			before := tt.Image()
			tt.Scroll(120, 260, 0, 173)
			tt.Advance(200 * time.Millisecond)
			if current, ok := tt.Find(title); !ok || current != header {
				t.Fatalf("sidebar header moved on scroll: before=%+v after=%+v", header, current)
			}
			if current, ok := tt.Find(view.text("sidebar.allArticles")); ok && current.Y >= first.Y {
				t.Fatal("subscription list did not scroll")
			}
			after := tt.Image()
			changed := toolbarBlurRegionChanged(before, after, image.Rect(42, 3, width-62, int(shellToolbarHeight)))
			if changed != test.blur {
				t.Fatalf("scroll changed toolbar backdrop=%t, want %t", changed, test.blur)
			}
			if directory := os.Getenv("CLIP_SIDEBAR_BLUR_REVIEW_IMAGES"); directory != "" && test.blur {
				writeToolbarBlurPreview(t, directory, test.name, theme.Border, before, after)
			}
			tt.Key(0, ui.KeyTab)
			if !tt.Focused(view.text("native.toggleSidebar")) {
				t.Fatal("sidebar toolbar no longer comes first in keyboard navigation")
			}
			if err := tt.Click(view.text("native.toggleSidebar")); err != nil || !view.state.SidebarCollapsed {
				t.Fatalf("overlay blocked the collapse button: %v", err)
			}
		})
	}
}

func toolbarBlurRegionChanged(before, after *image.RGBA, region image.Rectangle) bool {
	for pixelY := region.Min.Y; pixelY < region.Max.Y; pixelY++ {
		for pixelX := region.Min.X; pixelX < region.Max.X; pixelX++ {
			if before.RGBAAt(pixelX, pixelY) != after.RGBAAt(pixelX, pixelY) {
				return true
			}
		}
	}
	return false
}

func writeToolbarBlurPreview(t *testing.T, directory, name string, border ui.Color, before, after *image.RGBA) {
	t.Helper()
	const gutter = 12
	width, height := before.Bounds().Dx(), before.Bounds().Dy()
	preview := image.NewRGBA(image.Rect(0, 0, 2*width+gutter, height))
	border = border.SRGB()
	draw.Draw(preview, preview.Bounds(), image.NewUniform(color.RGBA{R: border.R, G: border.G, B: border.B, A: 255}), image.Point{}, draw.Src)
	draw.Draw(preview, before.Bounds(), before, image.Point{}, draw.Src)
	draw.Draw(preview, after.Bounds().Add(image.Pt(width+gutter, 0)), after, image.Point{}, draw.Src)
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(directory, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	encodeErr, closeErr := png.Encode(file, preview), file.Close()
	if encodeErr != nil || closeErr != nil {
		t.Fatal(encodeErr, closeErr)
	}
}
