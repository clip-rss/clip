package main

import (
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestShellCompositionKeepsShortcutsAndEscapeInsideInputMethod(t *testing.T) {
	view := &runtimeView{settings: store.Settings{Language: "zh", Theme: "light"}}
	refreshes := 0
	tt := ui.NewTester(func(c *ui.Context) { view.shell(c, func() { refreshes++ }) }, 800, 600)
	tt.Key(0, ui.KeySlash)
	tt.Compose("中文", 2)
	for _, key := range []ui.Key{ui.KeyR, ui.KeySlash, ui.KeyEscape, ui.KeyEnter} {
		tt.Key(0, key)
	}
	tt.Key(ui.Cmd, ui.KeyN)
	if refreshes != 0 || view.interactions.addOpen || !tt.Focused(view.text("toolbar.search.placeholder")) {
		t.Fatal("composition leaked a shortcut or changed focus")
	}
	tt.Compose("", 0)
	tt.Type("中文")
	if view.query != "中文" {
		t.Fatalf("committed Chinese input lost: %q", view.query)
	}
	tt.Key(0, ui.KeyEscape)
	openAddFeedDialog(t, tt, view)
	tt.Type("https://example.com/feed")
	tt.Compose("订阅", 2)
	tt.Key(0, ui.KeyEnter)
	if view.interactions.feedBusy {
		t.Fatal("candidate confirmation submitted subscription discovery")
	}
	tt.Key(0, ui.KeyEscape)
	if !view.interactions.addOpen {
		t.Fatal("candidate cancellation closed subscription modal")
	}
	tt.Compose("", 0)
	tt.Key(0, ui.KeyEscape)
	if view.interactions.addOpen || !tt.Focused(view.text("sidebar.addMenu")) {
		t.Fatal("Escape after composition did not close and return focus")
	}
}
