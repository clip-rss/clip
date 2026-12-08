package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// openSearchPanel opens the reader toolbar's search entry. The search field
// no longer exists in the shell until this panel is open.
func openSearchPanel(t *testing.T, tt *ui.Tester, v *runtimeView) {
	t.Helper()
	if err := tt.Click(v.text("native.search")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(150 * time.Millisecond)
}

// openAddFeedDialog picks the subscription entry from the sidebar's add menu.
// The former dedicated toolbar button is gone with the global toolbar.
func openAddFeedDialog(t *testing.T, tt *ui.Tester, v *runtimeView) {
	t.Helper()
	if err := tt.Click(v.text("sidebar.addMenu")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(150 * time.Millisecond)
	if err := tt.ChooseMenuItem(v.text("sidebar.contextMenu.addFeed")); err != nil {
		t.Fatal(err)
	}
}
