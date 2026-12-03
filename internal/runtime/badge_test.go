package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
)

type recordedBadge struct {
	count   int
	enabled bool
	err     error
}

func (b *recordedBadge) SetUnread(_ context.Context, count int, enabled bool) error {
	b.count, b.enabled = count, enabled
	return b.err
}

func TestSyncBadgeUsesStoredUnreadAndPreference(t *testing.T) {
	badge := &recordedBadge{}
	s, err := OpenServicesWithOptions(testPathsAt(t.TempDir()), ServiceOptions{Badge: badge})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	f := store.Feed{URL: "https://example.test/rss", Title: "Fixture", Status: "paused"}
	if err := s.Store.CreateFeed(&f); err != nil {
		t.Fatal(err)
	}
	item := store.Item{FeedID: f.ID, URL: "https://example.test/a", Title: "Unread", PublishedAt: time.Now()}
	if err := s.Store.CreateItem(&item); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncBadge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if badge.count != 1 || !badge.enabled {
		t.Fatalf("badge = %+v", badge)
	}
	if err := s.Store.MarkItemAsRead(item.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncBadge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if badge.count != 0 {
		t.Fatal("badge retained old unread count")
	}
	settings, err := s.Store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ShowUnreadBadge = false
	if err := s.Store.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncBadge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if badge.enabled {
		t.Fatal("badge ignored stored preference")
	}
	want := errors.New("platform badge error")
	badge.err = want
	if err := s.SyncBadge(context.Background()); !errors.Is(err, want) {
		t.Fatal("platform badge error lost")
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncBadge(context.Background()); !errors.Is(err, context.Canceled) {
		t.Fatalf("badge after shutdown: %v", err)
	}
}
