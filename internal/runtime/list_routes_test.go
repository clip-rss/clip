package runtime

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
)

func TestNativeListRoutesKeepBodiesLazyAndScopeLimit(t *testing.T) {
	s, err := OpenServices(testPathsAt(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	f := store.Feed{URL: "https://example.test/rss", Title: "Fixture", Status: "paused"}
	if err := s.Store.CreateFeed(&f); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2001; i++ {
		item := store.Item{FeedID: f.ID, URL: fmt.Sprintf("https://example.test/%d", i), Title: "Fixture", Content: "RSS body", PublishedAt: time.Unix(int64(i), 0), IsRead: i != 0, IsStarred: i == 0}
		if i == 0 {
			item.Note = "saved note"
		}
		if err := s.Store.CreateItem(&item); err != nil {
			t.Fatal(err)
		}
	}
	queue := make(chan func(), 1)
	r := NewReaderRequests(context.Background(), s, HostFuncs{UpdateFn: func(_ context.Context, fn func()) error { queue <- fn; return nil }})
	defer r.Close()
	for _, tc := range []struct {
		filter string
		feedID int64
		count  int
	}{
		{"all", 0, 2000}, {"unread", 0, 1}, {"starred", 0, 1}, {"hasNote", 0, 1},
		{"unread", f.ID, 0}, {"starred", f.ID, 0}, {"hasNote", f.ID, 0},
	} {
		t.Run(fmt.Sprintf("%s/%d", tc.filter, tc.feedID), func(t *testing.T) {
			r.SearchFiltered(tc.feedID, "", tc.filter, func(items []store.Item, err error) {
				if err != nil {
					t.Fatal(err)
				}
				if len(items) != tc.count {
					t.Fatalf("got %d items, want %d", len(items), tc.count)
				}
				for _, item := range items {
					if item.Content != "" || item.FullContent != "" {
						t.Fatal("list loaded article body")
					}
				}
			})
			select {
			case apply := <-queue:
				apply()
			case <-time.After(5 * time.Second):
				t.Fatal("list request timed out")
			}
		})
	}
}
