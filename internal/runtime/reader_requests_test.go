package runtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/store"
)

type fontHTTPFunc func(*http.Request) (*http.Response, error)

func (f fontHTTPFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFontRequestsRejectQueuedOldCatalogAndCanceledResult(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(api.FontCatalog{Version: 1, Fonts: []api.FontDef{{ID: "fixture", Name: strconv.Itoa(int(count.Add(1)))}}})
	}))
	defer srv.Close()
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	p := testPathsAt(t.TempDir())
	s, err := OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	client := &http.Client{Transport: fontHTTPFunc(func(r *http.Request) (*http.Response, error) {
		copy := r.Clone(r.Context())
		copy.URL = target
		copy.Host = target.Host
		return srv.Client().Transport.RoundTrip(copy)
	})}
	s.Business.Fonts = api.NewFontServiceWithPlatform(fetcher.NewClient(fetcher.WithHTTPClient(client)), client, api.FontPlatform{Directory: p.Fonts})
	queue := make(chan func(), 4)
	r := NewReaderRequests(context.Background(), s, HostFuncs{UpdateFn: func(_ context.Context, fn func()) error { queue <- fn; return nil }})
	defer r.Close()
	next := func() func() {
		t.Helper()
		select {
		case fn := <-queue:
			return fn
		case <-time.After(5 * time.Second):
			t.Fatal("font result missing")
			return nil
		}
	}
	var name string
	apply := func(catalog *api.FontCatalog, err error) {
		if err != nil {
			t.Fatal(err)
		}
		name = catalog.Fonts[0].Name
	}
	r.FontCatalog(apply)
	old := next()
	r.FontCatalog(apply)
	current := next()
	current()
	old()
	if name != "2" {
		t.Fatalf("stale font catalog applied: %s", name)
	}
	r.FontCatalog(apply)
	pending := next()
	r.CancelFont()
	pending()
	if name != "2" {
		t.Fatal("canceled font response applied")
	}
}

func TestReaderRequestsSuppressQueuedOldResultsAndClose(t *testing.T) {
	root := t.TempDir()
	s, err := OpenServices(testPathsAt(root))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	f := store.Feed{URL: "https://example.test/rss", Title: "Fixture", Status: "paused"}
	if err := s.Store.CreateFeed(&f); err != nil {
		t.Fatal(err)
	}
	a := store.Item{FeedID: f.ID, URL: "https://example.test/a", Title: "Alpha", PublishedAt: time.Now()}
	b := store.Item{FeedID: f.ID, URL: "https://example.test/b", Title: "Beta", PublishedAt: time.Now()}
	if err := s.Store.CreateItem(&a); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.CreateItem(&b); err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 8)
	r := NewReaderRequests(context.Background(), s, HostFuncs{UpdateFn: func(_ context.Context, fn func()) error { queue <- fn; return nil }})
	defer r.Close()
	next := func() func() {
		t.Helper()
		select {
		case fn := <-queue:
			return fn
		case <-time.After(5 * time.Second):
			t.Fatal("result not dispatched")
			return nil
		}
	}
	var selected int64
	apply := func(item *store.Item, err error) {
		if err != nil {
			t.Fatal(err)
		}
		selected = item.ID
	}
	r.Select(a.ID, apply)
	old := next()
	r.Select(b.ID, apply)
	current := next()
	current()
	old()
	if selected != b.ID {
		t.Fatal("old article result overwrote current selection")
	}
	var title string
	search := func(items []store.Item, err error) {
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 {
			t.Fatalf("unexpected search results: %d", len(items))
		}
		title = items[0].Title
	}
	r.Search(0, "Alpha", search)
	old = next()
	r.Search(0, "Beta", search)
	current = next()
	current()
	old()
	if title != "Beta" {
		t.Fatal("old search result overwrote current query")
	}
	called := false
	r.Select(a.ID, func(*store.Item, error) { called = true })
	pending := next()
	r.Close()
	pending()
	if called {
		t.Fatal("closed window received queued result")
	}
}
