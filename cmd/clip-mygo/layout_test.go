package main

import (
	"fmt"
	"testing"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestShellSelectionIsVisibleToAssistiveTechnology(t *testing.T) {
	view := &runtimeView{
		state: clipruntime.UIState{SidebarWidth: 260, ListWidth: 380}, sidebar: 260, list: 380,
		settings: store.Settings{Language: "en", Theme: "light"},
		feeds:    []store.Feed{{ID: 10, Title: "First feed"}, {ID: 20, Title: "Second feed"}},
		items:    []store.Item{{ID: 100, Title: "First article"}, {ID: 200, Title: "Second article"}},
		selected: &store.Item{ID: 100, Title: "First article"},
	}
	tt := ui.NewTester(func(c *ui.Context) { view.render(c) }, 1200, 800)
	check := func(label string, want bool) {
		t.Helper()
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || info.Checked != want {
			t.Fatalf("selection for %q = %+v found=%t, want checked=%t", label, info, ok, want)
		}
	}
	check(view.text("sidebar.allArticles"), true)
	check("First feed", false)
	if info, ok := tt.AccessByRole(ui.RoleMenuButton, view.text("article.filter.all")); !ok || !info.Checked {
		t.Fatal("current article filter is not exposed by the compact menu trigger")
	}
	check("First article", true)
	check("Second article", false)
	view.feedID = 20
	view.interactions.filter = "unread"
	view.selected = &store.Item{ID: 200, Title: "Second article"}
	view.items[0], view.items[1] = view.items[1], view.items[0]
	tt.Frame()
	check(view.text("sidebar.allArticles"), false)
	check("Second feed", true)
	if info, ok := tt.AccessByRole(ui.RoleMenuButton, view.text("article.filter.unread")); !ok || !info.Checked {
		t.Fatal("changed article filter is not exposed by the compact menu trigger")
	}
	check("First article", false)
	check("Second article", true)
}

func TestThreePaneBoundsAcrossLanguagesZoomAndCollapse(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			for _, width := range []int{800, 1200} {
				t.Run(fmt.Sprintf("%s/%g/%d", language, zoom, width), func(t *testing.T) {
					view := &runtimeView{state: clipruntime.UIState{SidebarWidth: 260, ListWidth: 380}, sidebar: 260, list: 380, settings: store.Settings{Language: language, Theme: "light"}}
					tt := ui.NewTester(func(c *ui.Context) {
						c.SetZoom(zoom)
						view.shell(c, func() {})
					}, width, 800)
					check := func(collapsed bool) {
						t.Helper()
						keys := []string{"sidebar.title", "native.articleList", "native.readerPane"}
						if collapsed {
							keys = keys[1:]
						}
						var previous ui.Rect
						for index, key := range keys {
							bounds, ok := tt.Find(view.text(key))
							if !ok || bounds.W <= 0 || bounds.H <= 0 || bounds.X < 0 || bounds.X+bounds.W > float32(width)+0.5 || bounds.Y+bounds.H > 800.5 {
								t.Fatalf("invalid pane %s: %+v found=%t", key, bounds, ok)
							}
							if index > 0 && bounds.X < previous.X+previous.W-0.5 {
								t.Fatalf("panes overlap: %+v %+v", previous, bounds)
							}
							previous = bounds
						}
					}
					check(false)
					// No service writes in this renderer-only layout test.
					view.state.SidebarCollapsed = true
					tt.Frame()
					check(true)
					view.state.SidebarCollapsed = false
					tt.Frame()
					check(false)
					if view.sidebar != 260 || view.list != 380 {
						t.Fatal("narrow rendering overwrote preferred column widths")
					}
				})
			}
		}
	}
}

func TestFocusLayoutSharesSelectionAndUsesIndependentBackground(t *testing.T) {
	view := &runtimeView{
		state:   clipruntime.UIState{SidebarWidth: 260, ListWidth: 380},
		sidebar: 260, list: 380,
		settings: store.Settings{Language: "en", Theme: "light", ReaderBackground: "dark", FocusBackground: "light"},
		selected: &store.Item{ID: 42, Title: "Selected fixture", Summary: "Shared summary", Content: "<p>Shared summary</p>", Note: "Retained note"},
		note:     "Retained note",
	}
	tt := ui.NewTester(func(c *ui.Context) {
		theme := shellTheme(view.settings.Theme, false)
		c.SetTheme(&theme)
		ui.Column(c).Fill().Children(func() {
			view.shell(c, func() {})
		})
	}, 1200, 800)
	assertPixel := func(background string) {
		t.Helper()
		pixel := tt.Image().RGBAAt(1100, 700)
		color := ui.RGB(pixel.R, pixel.G, pixel.B)
		if colorHex(color) != background {
			for _, label := range []string{"Selected fixture", "Shared summary", view.text("note.title")} {
				r, ok := tt.Find(label)
				t.Logf("%s: %+v %t", label, r, ok)
			}
			t.Fatalf("reader background = %s, want %s", colorHex(color), background)
		}
	}
	assertPixel("#1e1e1e")
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	if !view.interactions.focusMode || tt.HasText(view.text("sidebar.allArticles")) || !tt.HasText("Shared summary") {
		t.Fatal("focus shortcut did not show the shared reading pane")
	}
	for _, key := range []string{"native.toggleSidebar", "toolbar.settings", "article.filter.all", "native.search"} {
		if _, ok := tt.Find(view.text(key)); ok {
			t.Fatalf("focus mode still shows a column toolbar control: %s", key)
		}
	}
	if bar, ok := tt.AccessByRole(ui.RoleToolbar, view.text("native.readerActions")); !ok || bar.Bounds.Y != 0 {
		t.Fatalf("hidden main toolbar left a gap above the reader: %+v", bar)
	}
	assertPixel("#ffffff")
	view.status = "Fixture reading failure"
	tt.Frame()
	if !tt.HasText(view.status) {
		t.Fatal("focus layout hid reading errors")
	}
	view.status = ""
	tt.Key(0, ui.KeyEscape)
	if view.interactions.focusMode || !tt.HasText(view.text("sidebar.allArticles")) {
		t.Fatal("Escape did not restore three columns")
	}
	if _, ok := tt.Find(view.text("native.search")); !ok {
		t.Fatal("exiting focus did not restore the column toolbars")
	}
	if view.selected.ID != 42 || view.note != "Retained note" || view.sidebar != 260 || view.list != 380 {
		t.Fatal("layout switching changed selection, note or preferred widths")
	}
	assertPixel("#1e1e1e")
	if err := tt.Click(view.text("toolbar.focusMode")); err != nil {
		t.Fatal(err)
	}
	if !view.interactions.focusMode {
		t.Fatal("layout button did not enter focus")
	}
}
