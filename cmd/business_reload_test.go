package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/scheduler"
	"github.com/clip-rss/clip/internal/store"
)

// Refresh events arrive per feed; a burst must coalesce into a single
// background reload instead of running the database work on the UI thread
// for every event.
func TestBusinessRefreshEventsCoalesceAndReloadOffUIThread(t *testing.T) {
	root := t.TempDir()
	s, err := clipruntime.OpenServices(clipruntime.Paths{
		Root: root, Database: filepath.Join(root, "clip.db"),
		Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	feed := store.Feed{URL: "https://example.test/rss", Title: "Feed", Status: "paused"}
	if err := s.Store.CreateFeed(&feed); err != nil {
		t.Fatal(err)
	}
	first := store.Item{FeedID: feed.ID, Title: "a", URL: "https://example.test/a"}
	if err := s.Store.CreateItem(&first); err != nil {
		t.Fatal(err)
	}
	v, err := newRuntimeView(s)
	if err != nil {
		t.Fatal(err)
	}
	v.settings.Language = "en"
	v.items, err = s.Business.Items.ListItems(0, 2000, 0)
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 16)
	v.requests = clipruntime.NewReaderRequests(context.Background(), s, clipruntime.HostFuncs{
		UpdateFn: func(_ context.Context, fn func()) error { queue <- fn; return nil },
	})
	t.Cleanup(v.requests.Close)
	next := func() {
		t.Helper()
		select {
		case apply := <-queue:
			apply()
		case <-time.After(5 * time.Second):
			t.Fatal("request did not dispatch")
		}
	}

	second := store.Item{FeedID: feed.ID, Title: "b", URL: "https://example.test/b"}
	if err := s.Store.CreateItem(&second); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		v.businessEvent(scheduler.ItemsUpdatedEvent, map[string]any{"feedId": feed.ID, "newItems": 1})
	}
	if v.totalUnread != 1 {
		t.Fatalf("event reload touched UI state synchronously: totalUnread = %d", v.totalUnread)
	}
	next() // one coalesced snapshot apply
	next() // one article list refresh
	if v.totalUnread != 2 || len(v.items) != 2 {
		t.Fatalf("coalesced reload did not apply once: unread=%d items=%d", v.totalUnread, len(v.items))
	}
	select {
	case apply := <-queue:
		apply()
		t.Fatal("burst produced an extra reload")
	case <-time.After(150 * time.Millisecond):
	}
}
