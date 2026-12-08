package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
)

type recordedBadge struct {
	update BadgeUpdate
	err    error
}

func (b *recordedBadge) SetUnread(_ context.Context, update BadgeUpdate) error {
	b.update = update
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
	if badge.update != (BadgeUpdate{Count: 1, NotificationsEnabled: true}) {
		t.Fatalf("badge = %+v", badge)
	}
	settings, err := s.Store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ShowUnreadBadge = false
	settings.NotificationMode = store.NotifyOff
	if err := s.Store.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncBadge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if badge.update != (BadgeUpdate{}) {
		t.Fatalf("badge ignored stored preferences: %+v", badge.update)
	}
	settings.ShowUnreadBadge = true
	if err := s.Store.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncBadge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if badge.update != (BadgeUpdate{Count: 1}) {
		t.Fatalf("badge was suppressed with notifications off: %+v", badge.update)
	}
	if err := s.Store.MarkItemAsRead(item.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncBadge(context.Background()); err != nil {
		t.Fatal(err)
	}
	if badge.update.Count != 0 {
		t.Fatal("badge retained old unread count")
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
