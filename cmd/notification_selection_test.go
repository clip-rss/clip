package main

import (
	"context"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/scheduler"
)

func TestNotificationResetsScopeAndDeletedTargetClearsReader(t *testing.T) {
	v, next := actionFixture(t)
	id := v.items[0].ID
	v.query, v.categoryID, v.interactions.filter = "unrelated", 99, "starred"
	v.locateNotification(id)
	next()
	next()
	if v.selected == nil || v.selected.ID != id || v.query != "" || v.categoryID != 0 || v.interactions.filter != "all" {
		t.Fatal("notification did not resolve in neutral scope")
	}
	if err := v.services.Store.DeleteItem(id); err != nil {
		t.Fatal(err)
	}
	v.businessEvent(scheduler.ItemsUpdatedEvent, nil)
	next()
	if v.selected != nil || v.selectionLoading {
		t.Fatal("deleted article remained selected after refresh")
	}
	v.locateNotification(id)
	next()
	next()
	if v.selected != nil || v.status == "" || v.selectionLoading {
		t.Fatal("deleted notification target did not terminate with feedback")
	}
}

func TestNotificationBeforeRequestsReadyRetainsLatestTarget(t *testing.T) {
	v, next := actionFixture(t)
	requests := v.requests
	v.requests = nil
	first, last := v.items[0].ID, v.items[1].ID
	v.locateNotification(first)
	v.locateNotification(last)
	if v.pendingArticle != last || v.selected != nil {
		t.Fatal("early notification was not retained")
	}
	v.requests = requests
	v.locateNotification(v.pendingArticle)
	next()
	next()
	if v.pendingArticle != 0 || v.selected == nil || v.selected.ID != last {
		t.Fatal("pending notification was not consumed after requests became ready")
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
