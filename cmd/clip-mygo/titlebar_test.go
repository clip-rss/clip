package main

import (
	"testing"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

// Hidden title bars put native controls over the content. Each column's own
// toolbar must clear them: the sidebar takes the traffic lights on the left,
// the reader the window buttons on the right.
func TestColumnToolbarsClearNativeWindowControls(t *testing.T) {
	for _, bar := range []ui.TitleBar{
		{Height: 56, Right: 138, Bottom: 56},
		{Height: 48, Left: 80, Bottom: 38},
	} {
		for _, language := range []string{"zh", "zh-TW", "en"} {
			view := &runtimeView{settings: store.Settings{Language: language, Theme: "light"}, selected: &store.Item{ID: 1, Title: "Article"}}
			view.state.SidebarWidth, view.state.ListWidth = 250, 350
			view.sidebar, view.list = 250, 350
			tt := ui.NewTester(func(c *ui.Context) { view.shell(c, func() {}) }, 800, 600)
			tt.SetTitleBar(bar)
			tt.Frame()
			for _, key := range []string{"native.toggleSidebar", "sidebar.sort.title", "sidebar.addMenu"} {
				rect, ok := tt.Find(view.text(key))
				if !ok || rect.X < bar.Left || rect.X+rect.W > 800-bar.Right || rect.Y+rect.H > bar.Height {
					t.Fatalf("language=%s bar=%+v sidebar control=%s rect=%+v found=%t", language, bar, key, rect, ok)
				}
			}
			for _, key := range []string{"article.filter.all", "article.sort.newest", "native.articleActions"} {
				rect, ok := tt.Find(view.text(key))
				if !ok || rect.X < 0 || rect.X+rect.W > 800 || rect.Y+rect.H > bar.Height {
					t.Fatalf("language=%s bar=%+v list control=%s rect=%+v found=%t", language, bar, key, rect, ok)
				}
			}
			// The reader column can be narrow enough that its controls collapse
			// into one menu; that button must still clear the native controls.
			button, ok := tt.AccessByRole(ui.RoleMenuButton, view.text("native.readerActions"))
			if !ok || button.Bounds.X < bar.Left || button.Bounds.X+button.Bounds.W > 800-bar.Right || button.Bounds.Y+button.Bounds.H > bar.Height {
				t.Fatalf("language=%s bar=%+v reader menu rect=%+v found=%t", language, bar, button.Bounds, ok)
			}
			// In a cramped reader, settings and other actions may be inside
			// the menu, so only check their bounds when directly visible.
			for _, key := range []string{"toolbar.settings", "native.search", "reader.toolbar.star"} {
				rect, found := tt.Find(view.text(key))
				if found && (rect.X < bar.Left || rect.X+rect.W > 800-bar.Right || rect.Y+rect.H > bar.Height) {
					t.Fatalf("language=%s bar=%+v reader control=%s rect=%+v", language, bar, key, rect)
				}
			}
		}
	}
}

func TestFocusReaderClearsNativeWindowControls(t *testing.T) {
	for _, bar := range []ui.TitleBar{
		{Height: 56, Right: 138, Bottom: 56},
		{Height: 48, Left: 80, Bottom: 38},
	} {
		view := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Title: "Focus article", Content: "<p>Reading content</p>"}}
		view.interactions.focusMode = true
		tt := ui.NewTester(func(c *ui.Context) { view.shell(c, func() {}) }, 800, 600)
		tt.SetTitleBar(bar)
		for _, key := range []string{"reader.settings.title", "reader.toolbar.star", "focus.exit"} {
			rect, ok := tt.Find(view.text(key))
			if !ok || rect.X < bar.Left || rect.X+rect.W > 800-bar.Right || rect.Y+rect.H > bar.Height {
				t.Fatalf("bar=%+v focus control=%s rect=%+v found=%t", bar, key, rect, ok)
			}
		}
		if err := tt.Click(view.text("reader.settings.title")); err != nil || !view.typographyOpen {
			t.Fatalf("focus settings are not reachable below native controls: %v", err)
		}
		tt.Key(0, ui.KeyEscape)
		if err := tt.Click(view.text("focus.exit")); err != nil || view.interactions.focusMode {
			t.Fatalf("focus exit button did not restore the three columns: %v", err)
		}
	}
}
