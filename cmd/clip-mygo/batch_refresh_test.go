package main

import (
	"testing"

	"github.com/clip-rss/clip/internal/scheduler"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestFeedRefreshProgressEndsOnSuccessAndFailure(t *testing.T) {
	v, next := actionFixture(t)
	id := v.feeds[0].ID
	v.businessEvent(scheduler.FeedRefreshingEvent, map[string]any{"feedId": id})
	if !v.refreshingFeeds[id] {
		t.Fatal("refresh start was not applied")
	}
	tt := ui.NewTester(func(c *ui.Context) { v.feedRow(c, v.feeds[0], 0) }, 600, 100)
	if !tt.HasText(v.text("sidebar.refreshing")) {
		t.Fatal("feed progress was not rendered")
	}
	v.businessEvent(scheduler.ItemsUpdatedEvent, map[string]any{"feedId": id})
	next()
	if v.refreshingFeeds[id] {
		t.Fatal("successful refresh retained progress")
	}
	v.businessEvent(scheduler.FeedRefreshingEvent, map[string]any{"feedId": id})
	v.businessEvent(scheduler.FeedErrorEvent, map[string]any{"feedId": id, "error": "upstream failed"})
	next()
	if v.refreshingFeeds[id] || v.status != "upstream failed" {
		t.Fatal("failed refresh retained progress or lost error")
	}
	v.businessEvent(scheduler.FeedRefreshingEvent, map[string]any{"feedId": id})
	v.businessEvent(scheduler.FeedRefreshFinishedEvent, map[string]any{"feedId": id})
	if v.refreshingFeeds[id] {
		t.Fatal("canceled refresh retained progress")
	}
}

func TestBatchDeleteConfirmsAndPreservesUnselectedFeeds(t *testing.T) {
	v, next := actionFixture(t)
	first := v.feeds[0].ID
	other := store.Feed{Title: "Keep", URL: "https://example.test/keep", Status: "paused"}
	if err := v.services.Store.CreateFeed(&other); err != nil {
		t.Fatal(err)
	}
	v.reloadBusinessState()
	next()
	v.selectArticle(v.items[0].ID)
	next()
	v.multiSelect = true
	v.selectedFeeds = map[int64]bool{first: true}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { v.sidebarToolbar(c); v.feedTree(c) })
		v.treeEditorDialog(c)
	}, 600, 900)
	if err := tt.Click("Delete (1)"); err != nil {
		t.Fatal(err)
	}
	if !v.treeEdit.open || len(v.feeds) != 2 {
		t.Fatal("batch deletion skipped confirmation")
	}
	if err := tt.Click(v.text("native.cancel")); err != nil {
		t.Fatal(err)
	}
	if len(v.feeds) != 2 {
		t.Fatal("cancel deleted feeds")
	}
	if err := tt.Click("Delete (1)"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.text("native.confirm")); err != nil {
		t.Fatal(err)
	}
	next()
	if len(v.feeds) != 1 || v.feeds[0].ID != other.ID || v.selected != nil || len(v.selectedFeeds) != 0 {
		t.Fatal("batch deletion affected retained feed or left stale reader")
	}
}

func TestFeedEditorAndCleanReadKeepStarredArticles(t *testing.T) {
	v, next := actionFixture(t)
	v.setFilter("all")
	next()
	id := v.feeds[0].ID
	v.editTree("editFeed", id, 0)
	v.treeEdit.name, v.treeEdit.interval, v.treeEdit.maxItems = "Edited", 60, 500
	v.commitTreeEdit()
	next()
	if v.feeds[0].Title != "Edited" || v.feeds[0].UpdateInterval != 60 || v.feeds[0].MaxItems != 500 {
		t.Fatal("feed editor did not persist settings")
	}
	starred := v.items[0].ID
	if err := v.services.Business.Items.ToggleStar(starred); err != nil {
		t.Fatal(err)
	}
	ids := []int64{}
	for _, item := range v.items {
		ids = append(ids, item.ID)
	}
	if err := v.services.Business.Items.BatchMarkRead(ids); err != nil {
		t.Fatal(err)
	}
	v.editTree("cleanFeed", id, 0)
	v.commitTreeEdit()
	next()
	if len(v.items) != 1 || v.items[0].ID != starred {
		t.Fatal("clean read removed a starred article or retained unstarred read articles")
	}
}
