package main

import (
	"testing"

	"github.com/clip-rss/clip/internal/scheduler"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestSearchDebounceHistoryAndMouseExit(t *testing.T) {
	v, next := actionFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { v.shell(c, func() {}) }, 1200, 100)
	openSearchPanel(t, tt, v)
	tt.Type("a")
	next() // debounce dispatch
	next() // search result
	if len(v.state.SearchHistory) != 1 || v.state.SearchHistory[0] != "a" || len(v.items) != 1 || v.items[0].Title != "a" {
		t.Fatal("debounced search/history did not resolve")
	}
	tt.Frame()
	if err := tt.Click(v.text("toolbar.clearSearch")); err != nil {
		t.Fatal(err)
	}
	next()
	if v.query != "" || len(v.items) != 2 || len(v.state.SearchHistory) != 1 {
		t.Fatal("exiting search changed history or failed to restore the list")
	}
}

func TestBusinessRefreshPreservesReaderAndReloadsItemsAndCounts(t *testing.T) {
	v, next := actionFixture(t)
	v.selectArticle(v.items[0].ID)
	next()
	selected := v.selected
	item := store.Item{FeedID: v.feeds[0].ID, URL: "https://example.test/new", Title: "New article"}
	if err := v.services.Store.CreateItem(&item); err != nil {
		t.Fatal(err)
	}
	v.businessEvent(scheduler.ItemsUpdatedEvent, map[string]any{"feedId": item.FeedID, "newItems": 1})
	next() // coalesced state reload applied off the UI thread
	next() // article list refresh dispatched by the reload
	if len(v.items) != 3 || v.totalUnread != 3 {
		t.Fatal("background update did not refresh list/counts")
	}
	if v.selected != selected || v.selected.FullContent != "loaded full body" {
		t.Fatal("background update replaced the loaded reader")
	}
	v.businessEvent(scheduler.FeedErrorEvent, map[string]any{"error": "upstream failure"})
	next()
	if v.status != "upstream failure" {
		t.Fatal("list refresh erased feed failure")
	}
}
