package runtime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/clip-rss/clip/internal/scheduler"
	"github.com/clip-rss/clip/internal/store"
)

func TestNativeFacadeOfflineRefreshDoesNotFetchAndRecovers(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rss" {
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		w.Header().Set("Content-Type", "application/rss+xml")
		w.Write([]byte(`<rss version="2.0"><channel><title>Local</title><description>fixture</description><item><title>Recovered</title><link>https://example.test/entry</link></item></channel></rss>`))
	}))
	defer server.Close()
	s, err := OpenServices(testPathsAt(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	feed := store.Feed{URL: server.URL + "/rss", Title: "Local", Status: "active", MaxItems: 100, UpdateInterval: 30}
	if err := s.Store.CreateFeed(&feed); err != nil {
		t.Fatal(err)
	}
	s.Scheduler.SetOfflineMode(true)
	for i := 0; i < 2; i++ {
		if _, err := s.API().RefreshAll(context.Background()); !errors.Is(err, scheduler.ErrOffline) {
			t.Fatalf("offline refresh: %v", err)
		}
		result, err := s.API().RefreshFeed(context.Background(), feed.ID)
		if err != nil || !errors.Is(result.Err, scheduler.ErrOffline) {
			t.Fatalf("offline single refresh: %+v %v", result, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("offline refresh sent requests")
	}
	s.Scheduler.SetOfflineMode(false)
	result, err := s.API().RefreshFeed(context.Background(), feed.ID)
	if err != nil || result.Err != nil || result.NewItems != 1 || calls.Load() == 0 {
		t.Fatalf("recovery: %+v %v calls=%d", result, err, calls.Load())
	}
}
