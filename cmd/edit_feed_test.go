package main

import (
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestEditFeedPersistsURLAndCategoryWithoutLosingMetadata(t *testing.T) {
	v, next := actionFixture(t)
	category, err := v.services.Business.Categories.AddCategory("Reading", 0)
	if err != nil {
		t.Fatal(err)
	}
	v.reloadBusinessState()
	next()
	id := v.feeds[0].ID
	v.editTree("editFeed", id, 0)
	tt := ui.NewTester(v.treeEditorDialog, 800, 600)
	if !tt.Focused(v.text("feed.edit.url")) {
		t.Fatal("editing did not focus URL")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("  https://example.test/new-feed  ")
	tt.Key(0, ui.KeyTab)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("  Edited feed  ")
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(150 * time.Millisecond)
	if err := tt.Click("Reading"); err != nil {
		t.Fatal(err)
	}
	v.treeEdit.interval, v.treeEdit.maxItems = 75, 250
	if err := tt.Click(v.text("native.confirm")); err != nil {
		t.Fatal(err)
	}
	next()
	feed, err := v.services.Business.Feeds.GetFeed(id)
	if err != nil {
		t.Fatal(err)
	}
	if v.treeEdit.open || feed.URL != "https://example.test/new-feed" || feed.Title != "Edited feed" || feed.CategoryID == nil || *feed.CategoryID != category.ID || feed.UpdateInterval != 75 || feed.MaxItems != 250 || feed.Status != "paused" {
		t.Fatalf("edit did not persist expected fields: %+v, error=%s", feed, v.treeEdit.failure)
	}
	items, err := v.services.Business.Items.ListItems(id, 2000, 0)
	if err != nil || len(items) != 2 {
		t.Fatal("editing lost existing articles")
	}
	v.editTree("editFeed", id, 0)
	v.treeEdit.categoryID = 0
	v.commitTreeEdit()
	next()
	feed, err = v.services.Business.Feeds.GetFeed(id)
	if err != nil || feed.CategoryID != nil {
		t.Fatal("uncategorized edit was not persisted")
	}
	// A failed SQL update must leave the dialog retryable and all stored fields intact.
	other := store.Feed{URL: "https://example.test/conflict", Title: "Other", Status: "paused"}
	if err := v.services.Store.CreateFeed(&other); err != nil {
		t.Fatal(err)
	}
	v.editTree("editFeed", id, 0)
	v.treeEdit.url, v.treeEdit.name = other.URL, "Should not persist"
	v.commitTreeEdit()
	after, err := v.services.Business.Feeds.GetFeed(id)
	if err != nil || !v.treeEdit.open || v.treeEdit.failure == "" || after.URL != feed.URL || after.Title != feed.Title {
		t.Fatal("failed edit changed data or dismissed dialog")
	}
}

func TestEditFeedCancelAndEmptyURLPreserveData(t *testing.T) {
	v, _ := actionFixture(t)
	id := v.feeds[0].ID
	v.editTree("editFeed", id, 0)
	v.treeEdit.url = "  "
	v.treeEdit.name = "Changed"
	tt := ui.NewTester(v.treeEditorDialog, 800, 600)
	if err := tt.Click(v.text("native.confirm")); err != nil {
		t.Fatal(err)
	}
	if !v.treeEdit.open {
		t.Fatal("empty URL was accepted")
	}
	if err := tt.Click(v.text("native.cancel")); err != nil {
		t.Fatal(err)
	}
	feed, err := v.services.Business.Feeds.GetFeed(id)
	if err != nil || v.treeEdit.open || feed.URL != "https://example.test/rss" || feed.Title != "Feed" {
		t.Fatal("cancel or validation changed persisted feed")
	}
}
