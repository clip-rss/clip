package main

import (
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
)

func TestFaviconCacheDeduplicatesAndRejectsQueuedResultAfterClose(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = png.Encode(w, image.NewRGBA(image.Rect(0, 0, 16, 16)))
	}))
	defer server.Close()
	queue := make(chan func(), 4)
	cache := newFaviconCache(context.Background(), fetcher.NewClient(), func(apply func()) { queue <- apply })
	defer cache.close()
	cache.get(server.URL)
	cache.get(server.URL)
	var apply func()
	select {
	case apply = <-queue:
	case <-time.After(3 * time.Second):
		t.Fatal("favicon result missing")
	}
	apply()
	if cache.get(server.URL) == nil || calls.Load() != 1 {
		t.Fatal("favicon was not reused")
	}
	cache.get(server.URL + "/second")
	select {
	case apply = <-queue:
	case <-time.After(3 * time.Second):
		t.Fatal("second favicon result missing")
	}
	cache.close()
	apply()
	if cache.entries[server.URL+"/second"].image != nil {
		t.Fatal("closed window accepted queued favicon")
	}
}

func TestFaviconFailureUsesBackoffAndRejectsNonHTTP(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(404) }))
	defer server.Close()
	queue := make(chan func(), 1)
	cache := newFaviconCache(context.Background(), fetcher.NewClient(), func(apply func()) { queue <- apply })
	defer cache.close()
	cache.get("file:///private/icon.png")
	if len(cache.entries) != 0 {
		t.Fatal("non-HTTP source was accepted")
	}
	cache.get(server.URL)
	select {
	case apply := <-queue:
		apply()
	case <-time.After(3 * time.Second):
		t.Fatal("failure completion missing")
	}
	if cache.get(server.URL) != nil || calls.Load() != 1 {
		t.Fatal("failed icon did not retain fallback/backoff")
	}
}
