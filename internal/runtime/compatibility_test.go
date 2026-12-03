package runtime

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
)

// Seed using the legacy Store API and read back with both entry paths. This
// covers the current SQLite baseline, not every historical schema version.
func TestLegacyDatabaseSurvivesNativeRuntime(t *testing.T) {
	root := t.TempDir()
	p := Paths{Root: root, Database: root + "/clip.db", Fonts: root + "/fonts", Logs: root + "/logs"}
	legacy, err := store.NewWithPath(p.Database)
	if err != nil {
		t.Fatal(err)
	}
	feed := store.Feed{URL: "https://example.test/feed", Title: "Fixture", Status: "paused", UpdateInterval: 60, MaxItems: 100}
	if err := legacy.CreateFeed(&feed); err != nil {
		t.Fatal(err)
	}
	item := store.Item{FeedID: feed.ID, URL: "https://example.test/entry", Title: "Original", Author: "Author", Content: "<p>RSS</p>", Summary: "Summary", PublishedAt: time.Now().UTC().Truncate(time.Second)}
	if err := legacy.CreateItem(&item); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{legacy.MarkItemAsRead(item.ID), legacy.ToggleItemStar(item.ID), legacy.UpdateItemNote(item.ID, "preserved note"), legacy.SaveFullContent(item.ID, "<p>full content</p>")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	settings, err := legacy.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.Theme = "sepia"
	settings.ReaderFontFamily = "serif"
	settings.ReaderFontSize = 22
	if err := legacy.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	beforeItem, err := legacy.GetItem(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	beforeFeed, err := legacy.GetFeed(feed.ID)
	if err != nil {
		t.Fatal(err)
	}
	beforeSettings, err := legacy.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		s, err := OpenServices(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		gotItem, err := s.Store.GetItem(item.ID)
		if err != nil {
			t.Fatal(err)
		}
		gotFeed, err := s.Store.GetFeed(feed.ID)
		if err != nil {
			t.Fatal(err)
		}
		gotSettings, err := s.Store.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(gotItem, beforeItem) {
			t.Fatal("article fields changed")
		}
		if !reflect.DeepEqual(gotFeed, beforeFeed) {
			t.Fatal("feed fields changed")
		}
		if gotSettings != beforeSettings {
			t.Fatal("reading or application settings changed")
		}
		if err := s.Close(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	legacy, err = store.NewWithPath(p.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	got, err := legacy.GetItem(item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, beforeItem) {
		t.Fatal("legacy entry could not recover unchanged article")
	}
}

func TestNativeNoteSaveSurvivesImmediateClose(t *testing.T) {
	root := t.TempDir()
	p := Paths{Root: root, Database: root + "/clip.db", Fonts: root + "/fonts", Logs: root + "/logs"}
	s, err := OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	f := store.Feed{URL: "https://example.test/feed", Title: "Fixture", Status: "paused"}
	if err := s.Store.CreateFeed(&f); err != nil {
		t.Fatal(err)
	}
	i := store.Item{FeedID: f.ID, URL: "https://example.test/1", Title: "Fixture", PublishedAt: time.Now()}
	if err := s.Store.CreateItem(&i); err != nil {
		t.Fatal(err)
	}
	if err := s.API().SaveNote(i.ID, "saved before quit"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	legacy, err := store.NewWithPath(p.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	got, err := legacy.GetItem(i.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Note != "saved before quit" {
		t.Fatal("note lost on close")
	}
}
