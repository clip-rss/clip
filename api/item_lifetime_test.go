package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/store"
)

func TestStopItemRequestsCancelsExtractionBeforeStoreClose(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() }))
	defer srv.Close()
	st, err := store.NewWithPath(filepath.Join(t.TempDir(), "clip.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	feed := store.Feed{URL: srv.URL + "/rss", Title: "Fixture", Status: "paused"}
	if err := st.CreateFeed(&feed); err != nil {
		t.Fatal(err)
	}
	item := store.Item{FeedID: feed.ID, URL: srv.URL + "/article", Title: "Fixture", PublishedAt: time.Now()}
	if err := st.CreateItem(&item); err != nil {
		t.Fatal(err)
	}
	s := NewItemService(st, fetcher.New())
	result := make(chan error, 1)
	go func() { _, err := s.FetchFullContent(item.ID); result <- err }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("extraction did not start")
	}
	StopItemRequests(s)
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("extraction cancellation: %v", err)
	}
	got, err := st.GetItem(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.FullContent != "" {
		t.Fatal("canceled extraction wrote content")
	}
	if _, err := s.FetchFullContent(item.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("extraction after stop: %v", err)
	}
}
