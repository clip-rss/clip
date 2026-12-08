package main

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestReaderOriginalActionKeepsSelectionAndReportsFailure(t *testing.T) {
	v, _ := actionFixture(t)
	v.selected = &v.items[0]
	selected := v.selected
	tt := ui.NewTester(v.articleActions, 400, 200)
	label := v.text("reader.toolbar.openInBrowser")
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != selected.URL || v.selected != selected {
		t.Fatalf("original action changed reader or URL: %v", urls)
	}
	tt.FailOpenURL(errors.New("browser unavailable"))
	if err := tt.Click(label); err != nil || v.status != "browser unavailable" {
		t.Fatal("browser failure was lost", err)
	}
	selected.URL = "file:///private/data"
	tt.Frame()
	button, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok || !button.Disabled {
		t.Fatal("unsafe original URL remains enabled")
	}
}

func TestArticleQuickActionsDoNotChangeReaderSelection(t *testing.T) {
	v, next := actionFixture(t)
	target := v.items[0]
	v.selectArticle(v.items[1].ID)
	next()
	selected := v.selected
	tt := ui.NewTester(v.articleList, 340, 600)
	row, ok := tt.AccessByRole(ui.RoleButton, target.Title)
	if !ok {
		t.Fatal("article row missing")
	}
	tt.Move(row.Bounds.X+20, row.Bounds.Y+45)
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	star, ok := tt.Find(v.text("reader.toolbar.star"))
	delta := star.Y + star.H/2 - (row.Bounds.Y + row.Bounds.H/2)
	if !ok || delta < -1 || delta > 1 {
		t.Fatalf("quick star is not centered in article row: row=%+v star=%+v", row.Bounds, star)
	}
	if err := tt.Click(v.text("reader.toolbar.star")); err != nil {
		t.Fatal(err)
	}
	next()
	stored, err := v.services.Store.GetItem(target.ID)
	if err != nil || !stored.IsStarred {
		t.Fatalf("quick star was not persisted: %v", err)
	}
	if v.selected != selected || v.selected.ID == target.ID {
		t.Fatal("quick star selected its parent row")
	}
	if tt.HasText(v.text("reader.toolbar.openInBrowser")) {
		t.Fatal("list exposes an extra action absent from the retained row")
	}
}

func TestArticleQuickActionsKeyboard(t *testing.T) {
	v, _ := actionFixture(t)
	v.items = v.items[:1]
	v.items[0].URL = "file:///private/data"
	tt := ui.NewTester(v.articleList, 240, 600)
	// Filter, sort, bulk actions, and whole row precede its quick actions.
	for i := 0; i < 4; i++ {
		tt.Key(0, ui.KeyTab)
	}
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	if !tt.Focused(v.items[0].Title) {
		t.Fatal("keyboard cannot reach the article row")
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused(v.text("reader.toolbar.star")) {
		t.Fatal("keyboard cannot enter quick actions")
	}
	tt.Key(0, ui.KeyTab)
	if tt.Focused(v.text("reader.toolbar.openInBrowser")) {
		t.Fatal("invalid original URL should not be focusable")
	}
	if len(tt.OpenedURLs()) != 0 || v.selected != nil {
		t.Fatal("keyboard navigation caused an action")
	}
}
