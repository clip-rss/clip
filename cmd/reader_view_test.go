package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestRuntimeViewPersistsLayoutHistoryAndNote(t *testing.T) {
	root := t.TempDir()
	p := clipruntime.Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")}
	s, err := clipruntime.OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	settings, err := s.Store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	f := store.Feed{URL: "https://example.test/rss", Title: "Fixture", Status: "paused"}
	if err := s.Store.CreateFeed(&f); err != nil {
		t.Fatal(err)
	}
	item := store.Item{FeedID: f.ID, URL: "https://example.test/a", Title: "Alpha", PublishedAt: time.Now()}
	if err := s.Store.CreateItem(&item); err != nil {
		t.Fatal(err)
	}
	v, err := newRuntimeView(s)
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 4)
	v.requests = clipruntime.NewReaderRequests(context.Background(), s, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, fn func()) error { queue <- fn; return nil }})
	defer v.requests.Close()
	v.selected = &item
	tt := ui.NewTester(func(c *ui.Context) { v.shell(c, func() {}) }, 1200, 800)
	for _, drag := range []struct {
		label string
		delta float32
	}{{v.text("sidebar.title"), -20}, {v.text("native.articleList"), -40}} {
		pane, ok := tt.Find(drag.label)
		if !ok {
			t.Fatalf("pane missing: %s", drag.label)
		}
		x, y := pane.X+pane.W+0.5, pane.Y+pane.H/2
		tt.Press(x, y)
		tt.Move(x+drag.delta, y)
		tt.Release(x+drag.delta, y)
	}
	if v.sidebar != 250 || v.list != 350 {
		t.Fatalf("pointer drag did not resize both columns: %g/%g", v.sidebar, v.list)
	}
	if err := tt.Click(v.text("native.toggleSidebar")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeySlash)
	tt.Type("Alpha")
	tt.Key(0, ui.KeyEnter)
	select {
	case apply := <-queue:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("search response missing")
	}
	if len(v.items) != 1 || v.items[0].ID != item.ID {
		t.Fatal("UI search did not use service results")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("No matching article")
	tt.Key(0, ui.KeyEnter)
	select {
	case apply := <-queue:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("empty search response missing")
	}
	if len(v.items) != 0 {
		t.Fatal("unmatched search did not empty the list")
	}
	tt.Key(0, ui.KeyEscape)
	select {
	case apply := <-queue:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("cleared search response missing")
	}
	if v.query != "" || tt.Focused(v.text("toolbar.search.placeholder")) || v.interactions.historyOpen || len(v.items) != 1 {
		t.Fatal("Escape did not clear search, restore results and leave editing")
	}
	v.setFilter("starred")
	select {
	case apply := <-queue:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("filtered response missing")
	}
	if len(v.items) != 0 {
		t.Fatal("starred filter included unstarred article")
	}
	v.setFilter("unread")
	select {
	case apply := <-queue:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("filtered response missing")
	}
	if len(v.items) != 1 {
		t.Fatal("unread filter lost unread article")
	}
	v.fullLoading = true
	v.selectArticle(item.ID)
	if !v.selectionLoading || v.fullLoading {
		t.Fatal("selection did not enter loading and reset canceled full-content state")
	}
	tt.Frame()
	if !tt.HasText(v.text("reader.loadingContent")) {
		t.Fatal("selection loading feedback missing")
	}
	select {
	case apply := <-queue:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("selection response missing")
	}
	if v.selectionLoading || v.selected.ID != item.ID {
		t.Fatal("selection did not settle")
	}
	v.note = "persisted before close"
	tt.Frame()
	if err := v.flushNote(); err != nil {
		t.Fatal(err)
	}
	v.requests.Close()
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, err = clipruntime.OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	reopened, err := newRuntimeView(s)
	if err != nil {
		t.Fatal(err)
	}
	if !reopened.state.SidebarCollapsed || reopened.sidebar != 250 || reopened.list != 350 {
		t.Fatalf("layout lost: %+v", reopened.state)
	}
	if len(reopened.state.SearchHistory) != 2 || reopened.state.SearchHistory[0] != "No matching article" || reopened.state.SearchHistory[1] != "Alpha" {
		t.Fatal("history lost")
	}
	got, err := s.Store.GetItem(item.ID)
	if err != nil || got.Note != "persisted before close" {
		t.Fatalf("note lost: %v", err)
	}
	after, err := s.Store.GetSettings()
	if err != nil || after != settings {
		t.Fatal("native state changed legacy settings")
	}
}
