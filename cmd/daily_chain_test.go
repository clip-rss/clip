package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNativeDailyManageRefreshFindAndMarkChain(t *testing.T) {
	v, next := actionFixture(t)
	var revision atomic.Int32
	revision.Store(1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rss" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprintf(w, `<rss version="2.0"><channel><title>Daily feed</title><description>fixture</description><item><title>Daily searchable %d</title><link>https://example.test/daily/%d</link><description>RSS body</description></item></channel></rss>`, revision.Load(), revision.Load())
	}))
	defer server.Close()
	category, err := v.services.Business.Categories.AddCategory("Daily folder", 0)
	if err != nil {
		t.Fatal(err)
	}
	v.openAddFeed()
	v.interactions.feedURL = server.URL + "/rss"
	v.detectFeed()
	next()
	if v.interactions.preview == nil || v.interactions.preview.AlreadyAdded {
		t.Fatalf("detection failed: %s", v.interactions.feedError)
	}
	v.interactions.feedTitle, v.interactions.feedCategory = "Daily confirmed", category.ID
	v.addDetectedFeed()
	next()
	next()
	if len(v.items) != 1 || v.items[0].Content != "" {
		t.Fatal("creation did not load a lightweight initial article")
	}
	id, feedID := v.items[0].ID, v.feedID
	v.selectArticle(id)
	next()
	if v.selected == nil || v.selected.Content != "RSS body" {
		t.Fatal("article click did not load RSS body")
	}
	selected := v.selected
	revision.Store(2)
	result, err := v.services.API().RefreshFeed(context.Background(), feedID)
	if err != nil || result.Err != nil {
		t.Fatalf("refresh failed: %+v %v", result, err)
	}
	v.reloadBusinessState()
	next()
	if len(v.items) != 2 || v.selected != selected {
		t.Fatal("refresh did not retain reader and add new article")
	}
	v.selectScope(0, category.ID)
	next()
	if len(v.items) != 2 {
		t.Fatal("category scope lost articles")
	}
	v.query = "searchable 2"
	v.search()
	next()
	if len(v.items) != 1 {
		t.Fatalf("multiword search returned %d items", len(v.items))
	}
	v.selectArticle(v.items[0].ID)
	next()
	tt := ui.NewTester(v.articleActions, 600, 160)
	if err := tt.Click(v.text("reader.toolbar.star")); err != nil {
		t.Fatal(err)
	}
	next()
	if !v.selected.IsStarred {
		t.Fatal("star action did not update reader")
	}
	if err := tt.Click(v.text("reader.toolbar.markRead")); err != nil {
		t.Fatal(err)
	}
	next()
	if !v.selected.IsRead || v.unread[feedID] != 1 {
		t.Fatal("mark/count did not persist")
	}
	v.query = ""
	v.setFilter("starred")
	next()
	if len(v.items) != 1 || !v.items[0].IsStarred {
		t.Fatal("star filter did not find marked article")
	}
	v.openAddFeed()
	v.interactions.feedURL = server.URL + "/rss"
	v.detectFeed()
	next()
	if v.interactions.preview == nil || !v.interactions.preview.AlreadyAdded {
		t.Fatal("duplicate subscription was not detected")
	}
}
