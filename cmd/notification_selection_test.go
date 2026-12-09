package main

import (
	"context"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
)

func TestNotificationSelectsSourceWithoutOpeningArticle(t *testing.T) {
	v, next := actionFixture(t)
	id := v.items[0].ID
	feedID := v.items[0].FeedID
	v.selected = &v.items[1]
	v.query, v.categoryID, v.feedID = "unrelated", 99, 123
	v.interactions.filter = "starred"
	v.locateNotification(id)
	next()
	if v.feedID != feedID || v.categoryID != 0 || v.query != "" || v.interactions.filter != "all" {
		t.Fatalf("notification scope = feed %d category %d query %q filter %q", v.feedID, v.categoryID, v.query, v.interactions.filter)
	}
	if v.selected != nil || v.selectionLoading {
		t.Fatal("notification opened an article instead of only selecting its source")
	}
	if len(v.items) != 2 {
		t.Fatalf("selected source list = %d items, want 2", len(v.items))
	}
}

func TestDeletedNotificationTargetKeepsScopeAndReportsFeedback(t *testing.T) {
	v, _ := actionFixture(t)
	id := v.items[0].ID
	if err := v.services.Store.DeleteItem(id); err != nil {
		t.Fatal(err)
	}
	v.feedID, v.categoryID, v.query = 123, 99, "kept"
	v.locateNotification(id)
	if v.pendingArticle != 0 {
		t.Fatal("deleted notification target was still pending")
	}
	if v.feedID != 123 || v.categoryID != 99 || v.query != "kept" {
		t.Fatal("deleted notification target changed the current scope")
	}
	if v.status != v.text("article.empty.notificationMissing") {
		t.Fatalf("deleted notification feedback = %q", v.status)
	}
}

func TestNotificationBeforeRequestsReadyRetainsLatestTarget(t *testing.T) {
	v, next := actionFixture(t)
	requests := v.requests
	v.requests = nil
	first, last := v.items[0].ID, v.items[1].ID
	v.locateNotification(first)
	v.locateNotification(last)
	if v.pendingArticle != last || v.feedID != 0 {
		t.Fatal("early notification was not retained")
	}
	v.requests = requests
	v.locateNotification(v.pendingArticle)
	next()
	if v.pendingArticle != 0 || v.feedID != v.items[0].FeedID || v.selected != nil {
		t.Fatal("pending notification was not consumed after requests became ready")
	}
}

func TestNotificationExpandsCollapsedSourceParents(t *testing.T) {
	v, next := actionFixture(t)
	parent, child := store.Category{ID: 10, Name: "Parent"}, store.Category{ID: 11, Name: "Child"}
	child.ParentID = &parent.ID
	v.categories = []store.Category{parent, child}
	categoryID := child.ID
	for i := range v.feeds {
		v.feeds[i].CategoryID = &categoryID
	}
	v.state.CollapsedCategories = map[int64]bool{parent.ID: true, child.ID: true}
	v.locateNotification(v.items[0].ID)
	next()
	if v.state.CollapsedCategories[parent.ID] || v.state.CollapsedCategories[child.ID] {
		t.Fatal("collapsed ancestors still hide the notification source")
	}
}

func TestNotificationArticleIDRejectsInvalidTargets(t *testing.T) {
	for _, id := range []string{"", "feed:1", "article:", "article:0", "article:-1", "article:abc", "article:9223372036854775808"} {
		if _, ok := notificationArticleID(id); ok {
			t.Fatalf("accepted %q", id)
		}
	}
	if id, ok := notificationArticleID("article:42"); !ok || id != 42 {
		t.Fatal("valid notification rejected")
	}
}

func TestDeletingFeedRejectsAlreadyQueuedSelection(t *testing.T) {
	v, _ := actionFixture(t)
	v.requests.Close()
	queue := make(chan func(), 4)
	v.requests = clipruntime.NewReaderRequests(context.Background(), v.services, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, fn func()) error { queue <- fn; return nil }})
	defer v.requests.Close()
	v.selectArticle(v.items[0].ID)
	var stale func()
	select {
	case stale = <-queue:
	case <-time.After(time.Second):
		t.Fatal("selection did not queue")
	}
	v.editTree("deleteFeed", v.feeds[0].ID, 0)
	v.commitTreeEdit()
	stale()
	select {
	case apply := <-queue:
		apply()
	case <-time.After(time.Second):
		t.Fatal("reload did not queue")
	}
	if v.selected != nil || len(v.items) != 0 {
		t.Fatal("queued article result resurrected deleted source")
	}
}
