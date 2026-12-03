package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
)

func TestFixtureCreatesReviewStatesAndRefusesExistingDirectory(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "profile")
	anchor := time.Date(2026, 11, 20, 4, 0, 0, 0, time.UTC)
	if err := createFixture(directory, anchor); err != nil {
		t.Fatal(err)
	}
	if err := createFixture(directory, anchor); err == nil {
		t.Fatal("existing review data must not be modified")
	}
	db, err := store.OpenAt(filepath.Join(directory, "clip.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	feeds, err := db.ListFeeds()
	if err != nil || len(feeds) != 4 {
		t.Fatalf("feeds: %d, %v", len(feeds), err)
	}
	for _, feed := range feeds {
		if feed.Status != "paused" {
			t.Fatalf("fixture feed can refresh automatically: %s", feed.Status)
		}
		items, err := db.ListItemsByFeed(feed.ID, 2000, 0)
		if err != nil || len(items) != 150 {
			t.Fatalf("feed articles: %d, %v", len(items), err)
		}
		var read, starred, noted bool
		for _, item := range items {
			read = read || item.IsRead
			starred = starred || item.IsStarred
			noted = noted || item.Note != ""
		}
		if !read || !starred || !noted {
			t.Fatal("review states missing")
		}
	}
}

func TestReaderFixtureKeepsRSSAndFullContentSeparate(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "reader-profile")
	anchor := time.Date(2026, 11, 20, 4, 0, 0, 0, time.UTC)
	if err := createFixture(directory, anchor); err != nil {
		t.Fatal(err)
	}
	if err := addReaderFixture(directory, anchor); err != nil {
		t.Fatal(err)
	}
	db, err := store.OpenAt(filepath.Join(directory, "clip.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	items, err := db.ListAllItems(4, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 4 || items[0].Title != readerReviewTitle {
		t.Fatalf("reader samples=%+v", items)
	}
	item, err := db.GetItem(items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if item.Content != readerReviewContent || item.FullContent != readerReviewFull {
		t.Fatal("RSS/full source was overwritten")
	}
	if items[3].Content != "" || items[3].Summary == "" {
		t.Fatal("no-body fixture must retain only a list summary")
	}
}
