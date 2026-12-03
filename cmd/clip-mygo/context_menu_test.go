package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSidebarSortUsesSystemMenuAndPersistsSelection(t *testing.T) {
	v, _ := actionFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { v.sidebarToolbar(c) }, 260, 100)
	trigger := v.text("sidebar.sort.title")
	if err := tt.Click(trigger); err != nil {
		t.Fatal(err)
	}
	labels := make([]string, 0, 4)
	for _, choice := range []string{"default", "created", "unreadAsc", "unreadDesc"} {
		labels = append(labels, v.text("sidebar.sort."+choice))
	}
	if !slices.Equal(tt.Menu(), labels) {
		t.Fatalf("unexpected sidebar sort choices: %v", tt.Menu())
	}
	if _, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, v.text("sidebar.sort.default")); ok {
		t.Fatal("sort menu was drawn inside the window")
	}
	if err := tt.ChooseMenuItem(v.text("sidebar.sort.unreadDesc")); err != nil {
		t.Fatal(err)
	}
	saved, err := v.services.LoadUIState()
	if err != nil || saved.FeedSort != "unreadDesc" || v.state.FeedSort != "unreadDesc" {
		t.Fatalf("sort selection was not applied and saved: %+v, %v", saved, err)
	}
}

func TestFeedContextMenuKeyboardUsesSystemMenuAndRetainsFocus(t *testing.T) {
	v, _ := actionFixture(t)
	feed := v.feeds[0]
	tt := ui.NewTester(func(c *ui.Context) { v.feedRow(c, feed, 0) }, 500, 600)
	tt.Key(0, ui.KeyTab)
	if !tt.Focused(feed.Title) {
		t.Fatal("feed not keyboard reachable")
	}
	tt.Key(ui.Shift, ui.KeyF10)
	for _, key := range []string{"info", "deleteBatch", "delete"} {
		label := v.text("sidebar.contextMenu." + key)
		if !slices.Contains(tt.Menu(), label) {
			t.Fatalf("missing keyboard context menu item: %s", label)
		}
		if _, ok := tt.AccessByRole(ui.RoleMenuItem, label); ok {
			t.Fatal("context menu was drawn inside the window")
		}
	}
	tt.CloseMenu()
	if tt.Menu() != nil || !tt.Focused(feed.Title) || v.treeEdit.open || v.feedID != 0 {
		t.Fatal("dismissing menu lost focus, changed selection or opened a dialog")
	}
}
