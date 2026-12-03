package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/reader"
	"github.com/clip-rss/clip/internal/secret"
	"github.com/clip-rss/clip/internal/store"
	_ "github.com/wailsapp/wails/v3/pkg/application"
)

// Exercise actual persistence and extraction with the merged module graph.
// All data is synthetic; no process uses the user's application data directory.
func TestCompatibility(t *testing.T) {
	dir := t.TempDir()
	db, err := store.NewWithPath(filepath.Join(dir, "clip.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	feed := &store.Feed{URL: "https://example.invalid/feed", Title: "Baseline", Status: "active", UpdateInterval: 30, MaxItems: 100}
	if err := db.CreateFeed(feed); err != nil {
		t.Fatal(err)
	}
	item := &store.Item{FeedID: feed.ID, Title: "中文 baseline", URL: "https://example.invalid/article", Content: "<p>RSS original</p>", Note: "synthetic note", IsStarred: true, PublishedAt: time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)}
	if err := db.CreateItem(item); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetItem(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Content != item.Content || got.Note != item.Note || !got.IsStarred {
		t.Fatal("persisted fields changed")
	}
	cipher, err := secret.NewCipher(filepath.Join(dir, ".synckey"))
	if err != nil {
		t.Fatal(err)
	}
	token, err := cipher.Encrypt("synthetic-password")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveWebDAVConfig(store.WebDAVConfig{URL: "https://example.invalid/dav", Username: "fixture", EncryptedPassword: token}); err != nil {
		t.Fatal(err)
	}
	cfg, err := db.GetWebDAVConfig()
	if err != nil {
		t.Fatal(err)
	}
	plain, err := cipher.Decrypt(cfg.EncryptedPassword)
	if err != nil || plain != "synthetic-password" {
		t.Fatal("credential roundtrip failed")
	}
	html := "<html><body><article><h1>Baseline</h1><p>" + strings.Repeat("A reproducible article paragraph with enough readable content. ", 40) + "</p></article></body></html>"
	text, err := reader.Extract([]byte(html), "https://example.invalid/article")
	if err != nil || !strings.Contains(text, "reproducible article") {
		t.Fatalf("readability: %v", err)
	}
}
