package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/secret"
	"github.com/clip-rss/clip/internal/store"
)

func TestSnapshotScrubsCopyAndPreservesSource(t *testing.T) {
	source := t.TempDir()
	s, err := store.NewWithPath(filepath.Join(source, "clip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	f := &store.Feed{URL: "https://private.invalid/feed", Title: "private source", Status: "active", UpdateInterval: 30, MaxItems: 100}
	if err := s.CreateFeed(f); err != nil {
		t.Fatal(err)
	}
	i := &store.Item{FeedID: f.ID, Title: "private title", Content: "private body", Note: "private note", URL: "https://private.invalid/article", IsRead: true, IsStarred: true, PublishedAt: time.Now()}
	if err := s.CreateItem(i); err != nil {
		t.Fatal(err)
	}
	if _, err := secret.NewCipher(filepath.Join(source, ".synckey")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(source, "fonts"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "fonts", "test.ttf"), []byte("synthetic font fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "snapshot")
	// Keep the source open in WAL mode to exercise a consistent snapshot.
	if err := run(source, out); err != nil {
		t.Fatal(err)
	}
	original, err := s.GetItem(i.ID)
	if err != nil || original.Content != "private body" || original.Note != "private note" {
		t.Fatalf("source changed: %v", err)
	}
	db, err := sql.Open("sqlite", filepath.Join(out, "clip.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var title, content, note string
	var read, star bool
	if err := db.QueryRow("SELECT title,content,note,is_read,is_starred FROM items WHERE id=?", i.ID).Scan(&title, &content, &note, &read, &star); err != nil {
		t.Fatal(err)
	}
	if title == i.Title || content == i.Content || note == i.Note || !read || !star {
		t.Fatal("copy not scrubbed or state lost")
	}
	if err := run(source, out); err == nil {
		t.Fatal("existing output accepted")
	}
}
