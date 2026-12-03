package runtime

import (
	"context"
	"github.com/clip-rss/clip/internal/store"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFacadeRefreshPersistsFeed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Fixture</title><link>https://example.test</link><description>test</description><item><guid>fixture-1</guid><title>Entry</title><link>https://example.test/1</link><description>body</description></item></channel></rss>`))
	}))
	defer srv.Close()
	p := Paths{Root: t.TempDir()}
	p.Database = p.Root + "/clip.db"
	p.Fonts = p.Root + "/fonts"
	p.Logs = p.Root + "/logs"
	s, err := OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	f := store.Feed{URL: srv.URL, Title: "Fixture", UpdateInterval: 60, MaxItems: 100, Status: "active"}
	if err := s.Store.CreateFeed(&f); err != nil {
		t.Fatal(err)
	}
	got, err := s.API().RefreshFeed(context.Background(), f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Err != nil {
		t.Fatal(got.Err)
	}
	items, err := s.Store.ListItemsByFeed(f.ID, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Title != "Entry" {
		t.Fatalf("refresh not persisted: %#v", items)
	}
}
