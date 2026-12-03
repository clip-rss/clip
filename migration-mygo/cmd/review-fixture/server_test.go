package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
)

func TestReviewServerSupportsRealAddRefreshAndDeduplication(t *testing.T) {
	server := httptest.NewUnstartedServer(nil)
	base := "http://" + server.Listener.Addr().String()
	server.Config.Handler = reviewHandler(base, time.Date(2026, 11, 20, 4, 0, 0, 0, time.UTC))
	server.Start()
	defer server.Close()
	root := t.TempDir()
	services, err := clipruntime.OpenServices(clipruntime.Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")})
	if err != nil {
		t.Fatal(err)
	}
	defer services.Close(context.Background())
	preview, err := services.Business.Feeds.PreviewFeed(base + "/rss")
	if err != nil || preview == nil {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	feed, err := services.Business.Feeds.AddFeed(base+"/rss", 0)
	if err != nil {
		t.Fatal(err)
	}
	if feed.Icon != base+"/favicon.ico" {
		t.Fatalf("local favicon not discovered: %q", feed.Icon)
	}
	response, err := http.Post(base+"/advance", "application/x-www-form-urlencoded", nil)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	for count := 0; count < 2; count++ {
		outcome, err := services.Business.Feeds.RefreshFeed(feed.ID)
		if err != nil || outcome.Error != "" {
			t.Fatalf("refresh: %+v %v", outcome, err)
		}
	}
	items, err := services.Store.ListItemsByFeed(feed.ID, 100, 0)
	if err != nil || len(items) != 2 {
		t.Fatalf("expected one new article without duplicates: %d, %v", len(items), err)
	}
	for _, item := range items {
		response, err := http.Get(item.URL)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("original not available: %d", response.StatusCode)
		}
	}
	if _, err := services.Business.Feeds.PreviewFeed(base + "/error"); err == nil {
		t.Fatal("503 endpoint did not fail preview")
	}
}
