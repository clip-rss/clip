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

func actionFixture(t *testing.T) (*runtimeView, func()) {
	t.Helper()
	root := t.TempDir()
	s, err := clipruntime.OpenServices(clipruntime.Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	f := store.Feed{URL: "https://example.test/rss", Title: "Feed", Status: "paused"}
	if err := s.Store.CreateFeed(&f); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{"a", "b"} {
		item := store.Item{FeedID: f.ID, Title: url, URL: "https://example.test/" + url, Content: "RSS body", FullContent: "loaded full body"}
		if err := s.Store.CreateItem(&item); err != nil {
			t.Fatal(err)
		}
		if err := s.Store.SaveFullContent(item.ID, item.FullContent); err != nil {
			t.Fatal(err)
		}
	}
	v, err := newRuntimeView(s)
	if err != nil {
		t.Fatal(err)
	}
	v.settings.Language, v.settings.AutoMarkReadDelay = "en", -1
	v.items, err = s.Business.Items.ListItems(0, 2000, 0)
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 16)
	v.requests = clipruntime.NewReaderRequests(context.Background(), s, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, fn func()) error { queue <- fn; return nil }})
	t.Cleanup(v.requests.Close)
	return v, func() {
		t.Helper()
		select {
		case apply := <-queue:
			apply()
		case <-time.After(5 * time.Second):
			t.Fatal("request did not dispatch")
		}
	}
}

func TestArticleActionsPersistAndKeepReadingBodyAndCounts(t *testing.T) {
	v, next := actionFixture(t)
	id := v.items[0].ID
	v.selectArticle(id)
	next()
	selected := v.selected
	tt := ui.NewTester(func(c *ui.Context) { v.articleActions(c) }, 500, 200)
	if err := tt.Click(v.text("reader.toolbar.markRead")); err != nil {
		t.Fatal(err)
	}
	next()
	if !v.selected.IsRead || v.selected.ReadAt == nil || v.totalUnread != 1 {
		t.Fatal("read/count state was not updated")
	}
	if v.selected != selected || v.selected.FullContent != "loaded full body" {
		t.Fatal("marking replaced the loaded reader")
	}
	tt.Frame()
	if err := tt.Click(v.text("reader.toolbar.markUnread")); err != nil {
		t.Fatal(err)
	}
	next()
	if v.selected.IsRead || v.totalUnread != 2 {
		t.Fatal("unread/count state was not restored")
	}
	tt.Frame()
	if err := tt.Click(v.text("reader.toolbar.star")); err != nil {
		t.Fatal(err)
	}
	next()
	stored, err := v.services.Store.GetItem(id)
	if err != nil || !stored.IsStarred || !v.selected.IsStarred {
		t.Fatal("star did not persist")
	}
	v.markVisibleRead()
	next()
	if v.totalUnread != 0 {
		t.Fatal("batch mark left unread articles")
	}
	for _, item := range v.items {
		if !item.IsRead {
			t.Fatal("batch state did not refresh")
		}
	}
}

func TestBulkStarOnlyChangesVisibleUnstarredArticles(t *testing.T) {
	for _, alreadyStarred := range []bool{false, true} {
		v, next := actionFixture(t)
		target, outside := v.items[0], v.items[1]
		v.selectArticle(outside.ID)
		next()
		selected := v.selected
		if alreadyStarred {
			if err := v.services.Business.Items.ToggleStar(target.ID); err != nil {
				t.Fatal(err)
			}
			v.syncArticleMetadata(target.ID)
		}
		v.items = v.items[:1]
		tt := ui.NewTester(v.articleList, 380, 600)
		if err := tt.Click(v.text("native.articleActions")); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(v.text("article.actions.batchStar")); err != nil {
			t.Fatal(err)
		}
		next()
		stored, err := v.services.Store.GetItem(target.ID)
		if err != nil || !stored.IsStarred {
			t.Fatalf("visible article not starred: %+v %v", stored, err)
		}
		storedOutside, err := v.services.Store.GetItem(outside.ID)
		if err != nil || storedOutside.IsStarred || v.selected != selected || v.selected.IsStarred {
			t.Fatal("bulk operation changed an article outside the displayed scope or replaced reader")
		}
	}
}

func TestAutomaticReadImmediateOffAndCanceledBySelection(t *testing.T) {
	v, next := actionFixture(t)
	a, b := v.items[0].ID, v.items[1].ID
	v.selectArticle(a)
	next()
	if v.selected.IsRead {
		t.Fatal("disabled automatic read marked the article")
	}
	v.settings.AutoMarkReadDelay = 5000
	v.selectArticle(a)
	next()
	// Switching must cancel a's delay before marking the new selection.
	v.settings.AutoMarkReadDelay = 0
	v.selectArticle(b)
	next() // selection b
	next() // list refresh after marking b
	item, err := v.services.Store.GetItem(a)
	if err != nil || item.IsRead {
		t.Fatal("switching failed to cancel automatic read")
	}
	if !v.selected.IsRead || v.selected.ID != b {
		t.Fatal("current selection was not automatically read")
	}
	v.settings.AutoMarkReadDelay = 0
	v.selectArticle(a)
	next()
	next()
	if !v.selected.IsRead || v.totalUnread != 0 {
		t.Fatal("immediate automatic read failed")
	}
}

func TestSwitchArticlesKeepsListStableDuringAutoRead(t *testing.T) {
	for _, filter := range []string{"all", "unread"} {
		t.Run(filter, func(t *testing.T) {
			view, next := actionFixture(t)
			view.settings.AutoMarkReadDelay = 0
			view.settings.LiquidGlass = true
			view.setFilter(filter)
			next()
			items := view.sortedItems()
			window := ui.NewTester(view.articleList, 380, 400)
			for index, item := range items {
				before, ok := window.AccessByRole(ui.RoleButton, item.Title)
				if !ok {
					t.Fatalf("missing article %q", item.Title)
				}
				window.ClickAt(before.Bounds.X+40, before.Bounds.Y+20)
				next()
				window.Frame()
				pending, ok := window.AccessByRole(ui.RoleButton, item.Title)
				if !ok || pending.Bounds != before.Bounds || window.HasText(view.text("native.loading")) {
					t.Fatalf("marking %q read interrupted the list: %v -> %v", item.Title, before.Bounds, pending.Bounds)
				}
				if view.selected == nil || view.selected.ID != item.ID || !view.selected.IsRead {
					t.Fatal("clicked article was not selected and marked read")
				}
				next()
				window.Frame()
				want := len(items)
				if filter == "unread" {
					want -= index + 1
				}
				if len(view.items) != want {
					t.Fatalf("%q filter contains %d rows, want %d", filter, len(view.items), want)
				}
			}
		})
	}
}

func TestFailedBackgroundArticleRefreshKeepsList(t *testing.T) {
	view, next := actionFixture(t)
	view.search()
	next()
	title := view.items[0].Title
	window := ui.NewTester(view.articleList, 380, 400)
	before, ok := window.AccessByRole(ui.RoleButton, title)
	if !ok {
		t.Fatalf("missing article %q", title)
	}
	if err := view.services.Store.Close(); err != nil {
		t.Fatal(err)
	}
	view.loadItems(false)
	next()
	window.Frame()
	after, ok := window.AccessByRole(ui.RoleButton, title)
	if !ok || after.Bounds != before.Bounds || view.status == "" || view.listError != "" {
		t.Fatalf("background failure disturbed the list or was not reported: %v -> %v, status=%q, list error=%q", before.Bounds, after.Bounds, view.status, view.listError)
	}
}

func TestFailedMarkDoesNotChangeWindowMetadata(t *testing.T) {
	v, next := actionFixture(t)
	v.selectArticle(v.items[0].ID)
	next()
	if err := v.services.Store.Close(); err != nil {
		t.Fatal(err)
	}
	v.markArticle(v.selected.ID, true)
	if v.status == "" || v.selected.IsRead {
		t.Fatal("failed mark changed UI state or hid the error")
	}
}

func TestNoteMarkerAndNotedFilterFollowSavedNote(t *testing.T) {
	v, next := actionFixture(t)
	v.selectArticle(v.items[0].ID)
	next()
	v.interactions.filter = "hasNote"
	v.note = "saved note"
	if err := v.flushNote(); err != nil {
		t.Fatal(err)
	}
	next()
	if len(v.items) != 1 || v.items[0].Note != "saved note" {
		t.Fatal("saved note marker/filter did not refresh")
	}
	v.note = ""
	if err := v.flushNote(); err != nil {
		t.Fatal(err)
	}
	next()
	if len(v.items) != 0 || v.selected == nil || v.selected.FullContent != "loaded full body" {
		t.Fatal("clearing note did not update filter or lost reader")
	}
}
