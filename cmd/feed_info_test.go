package main

import (
	"errors"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestFeedInfoShowsGroupsMetadataAndErrorState(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		categoryID := int64(3)
		failure := "Upstream unavailable"
		feed := store.Feed{ID: 1, Title: "Review feed", URL: "https://example.com/feed", Link: "https://example.com", Description: "A review feed", CategoryID: &categoryID, MaxItems: 100, Status: "paused", CreatedAt: time.Date(2020, 1, 2, 0, 0, 0, 0, time.Local)}
		v := &runtimeView{settings: store.Settings{Language: language}, categories: []store.Category{{ID: 3, Name: "Reading"}}, unread: map[int64]int{1: 12}}
		tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).FillWidth().Children(func() { v.feedInfoContent(c, feed) }) }, 480, 2000)
		for _, key := range []string{"section.basic", "section.stats", "section.time", "category", "updateInterval", "maxItems", "createdAt", "lastUpdated", "intervalManual"} {
			if !tt.HasText(v.text("feed.info." + key)) {
				t.Fatalf("missing information field %s/%s", language, key)
			}
		}
		if !tt.HasText("Reading") || !tt.HasText("2020-01-02") || tt.HasText(v.text("feed.info.section.error")) {
			t.Fatal("category, timeline or error visibility mismatch")
		}
		feed.Status, feed.ErrorCount, feed.LastError = "error", 3, &failure
		tt.Frame()
		if !tt.HasText(v.text("feed.info.section.error")) {
			t.Fatal("error section missing")
		}
		if _, ok := tt.AccessByRole(ui.RoleAlert, failure); !ok {
			t.Fatal("last error is not exposed")
		}
	}
}

func TestFeedInfoLinksOpenAndReportFailure(t *testing.T) {
	v := &runtimeView{settings: store.Settings{Language: "en"}}
	feed := store.Feed{ID: 1, URL: "https://example.com/feed", Link: "https://example.com", Status: "paused"}
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).FillWidth().Children(func() { v.feedInfoContent(c, feed) }) }, 480, 2000)
	cursorAt := func(name string, want ui.Cursor) {
		t.Helper()
		link, ok := tt.AccessByRole(ui.RoleLink, name)
		if !ok {
			t.Fatalf("link %q is not exposed", name)
		}
		tt.Move(link.Bounds.X+link.Bounds.W/2, link.Bounds.Y+link.Bounds.H/2)
		tt.Frame()
		if got := tt.Cursor(); got != want {
			t.Fatalf("link %q shows cursor %v, want %v", name, got, want)
		}
	}
	for _, address := range []string{feed.URL, feed.Link} {
		cursorAt(address, ui.CursorPointer)
		if err := tt.Click(address); err != nil {
			t.Fatal(err)
		}
	}
	opened := tt.OpenedURLs()
	if len(opened) != 2 || opened[0] != feed.URL || opened[1] != feed.Link {
		t.Fatalf("incorrect info links: %v", opened)
	}
	tt.FailOpenURL(errors.New("Browser unavailable"))
	if err := tt.Click(feed.Link); err != nil {
		t.Fatal(err)
	}
	if v.treeEdit.failure != "Browser unavailable" {
		t.Fatal("browser error was lost")
	}
	attempts := len(tt.OpenedURLs())
	feed.Link = "file:///private/data"
	tt.Frame()
	cursorAt(feed.Link, ui.CursorNotAllowed)
	if err := tt.Click(feed.Link); err != nil {
		t.Fatal(err)
	}
	if len(tt.OpenedURLs()) != attempts {
		t.Fatal("invalid website link was opened")
	}
}
