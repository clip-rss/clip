package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestReadingAndFilterShortcutsUseServicesAndProtectEditing(t *testing.T) {
	root := t.TempDir()
	services, err := clipruntime.OpenServices(clipruntime.Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")})
	if err != nil {
		t.Fatal(err)
	}
	defer services.Close(context.Background())
	feed := store.Feed{URL: "https://example.test/rss", Title: "Fixture", Status: "paused"}
	if err := services.Store.CreateFeed(&feed); err != nil {
		t.Fatal(err)
	}
	items := []store.Item{
		{FeedID: feed.ID, Title: "First", URL: "https://example.test/1", Content: strings.Repeat("<p>Long reading paragraph</p>", 120)},
		{FeedID: feed.ID, Title: "Second", URL: "https://example.test/2", Content: strings.Repeat("<p>Second long reading paragraph</p>", 120)},
	}
	for index := range items {
		if err := services.Store.CreateItem(&items[index]); err != nil {
			t.Fatal(err)
		}
	}
	view, err := newRuntimeView(services)
	if err != nil {
		t.Fatal(err)
	}
	view.settings.Language = "en"
	view.settings.AutoMarkReadDelay = -1 // Isolate navigation from automatic mark requests.
	view.items, view.selected = items, &items[0]
	view.interactions.focusMode = true
	queue := make(chan func(), 8)
	view.requests = clipruntime.NewReaderRequests(context.Background(), services, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, apply func()) error { queue <- apply; return nil }})
	defer view.requests.Close()
	applyNext := func() {
		t.Helper()
		select {
		case apply := <-queue:
			apply()
		case <-time.After(5 * time.Second):
			t.Fatal("shortcut request did not dispatch")
		}
	}
	tt := ui.NewTester(func(c *ui.Context) {
		view.shell(c, func() {})
	}, 1200, 800)
	if view.readerScroll.MaxY <= 0 {
		t.Fatal("long fixture did not create a scrollable reader")
	}
	tt.Key(0, ui.KeySpace)
	if view.readerScroll.Y <= 0 {
		t.Fatal("Space did not page the reader")
	}
	tt.Key(ui.Shift, ui.KeySpace)
	if view.readerScroll.Y != 0 {
		t.Fatal("Shift+Space did not page back")
	}
	view.note = "Saved before switching"
	tt.Key(0, ui.KeySpace)
	if view.readerScroll.Y <= 0 {
		t.Fatal("reader did not scroll before article switch")
	}
	tt.Key(0, ui.KeyJ)
	applyNext() // saved-note list/marker refresh, flushed by navigation
	applyNext()
	tt.Frame()
	if view.selected.ID != items[1].ID {
		t.Fatal("J did not select next article through service")
	}
	if view.readerScroll.Y != 0 {
		t.Fatal("new article inherited previous article scroll position")
	}
	saved, err := services.Store.GetItem(items[0].ID)
	if err != nil || saved.Note != "Saved before switching" {
		t.Fatal("J discarded note edits")
	}
	tt.Key(0, ui.KeyK)
	applyNext()
	tt.Frame()
	if view.selected.ID != items[0].ID {
		t.Fatal("K did not select previous article")
	}
	tt.Key(0, ui.KeyDown)
	applyNext()
	tt.Frame()
	if view.selected.ID != items[1].ID {
		t.Fatal("Down did not select next article")
	}
	tt.Key(0, ui.KeyUp)
	applyNext()
	tt.Frame()
	if view.selected.ID != items[0].ID {
		t.Fatal("Up did not select previous article")
	}
	// At the beginning K must not schedule an out-of-bounds request.
	tt.Key(0, ui.KeyK)
	if view.selectionLoading {
		t.Fatal("K at the first item scheduled another selection")
	}
	tt.Key(0, ui.KeyEscape)
	for _, test := range []struct {
		key    ui.Key
		filter string
	}{{ui.Key3, "starred"}, {ui.Key2, "unread"}, {ui.Key1, "all"}} {
		tt.Key(ui.Cmd, test.key)
		applyNext()
		tt.Frame()
		if view.interactions.filter != test.filter {
			t.Fatalf("filter shortcut did not select %s", test.filter)
		}
		if test.filter == "starred" && len(view.items) != 0 {
			t.Fatal("starred shortcut displayed unstarred items")
		}
	}
	tt.Key(0, ui.KeySlash)
	tt.Key(ui.Cmd, ui.Key3)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	if view.interactions.filter != "all" || view.interactions.focusMode {
		t.Fatal("filter or layout shortcut escaped text input")
	}
	// Focus a non-requesting toolbar button (the reader search entry opens
	// the query panel now instead of submitting a search).
	if err := tt.Click(view.text("article.sort.newest")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// Focused button Space retains normal activation and does not page.
	view.readerScroll.Y = 0
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if view.readerScroll.Y != 0 {
		t.Fatal("Space on a button also paged the reader")
	}
}
