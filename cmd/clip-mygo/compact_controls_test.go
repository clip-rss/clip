package main

import (
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestCompactArticleMenusPreserveScopeAndKeyboardReturn(t *testing.T) {
	v, next := actionFixture(t)
	tt := ui.NewTester(v.articleList, 380, 600)
	if err := tt.Click(v.text("article.filter.unread")); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(v.text("article.filter.starred")); err != nil {
		t.Fatal(err)
	}
	next()
	tt.Frame()
	if v.interactions.filter != "starred" {
		t.Fatal("menu did not update the business query filter")
	}
	if err := tt.Click(v.text("article.sort.newest")); err != nil {
		t.Fatal(err)
	}
	if !v.interactions.oldestFirst {
		t.Fatal("sort selection was lost")
	}
	if err := tt.Click(v.text("article.filter.starred")); err != nil {
		t.Fatal(err)
	}
	tt.CloseMenu()
	if !tt.Focused(v.text("article.filter.starred")) {
		t.Fatal("closing the menu lost filter trigger focus")
	}
}

func TestSubscriptionDialogOutsideClickKeepsDraft(t *testing.T) {
	v := &runtimeView{settings: store.Settings{Language: "en"}}
	v.interactions.addOpen = true
	v.interactions.feedURL = "https://example.test/draft.xml"
	tt := ui.NewTester(v.addFeedDialog, 800, 600)
	tt.Advance(200 * time.Millisecond)
	tt.ClickAt(4, 4)
	if !v.interactions.addOpen || v.interactions.feedURL != "https://example.test/draft.xml" {
		t.Fatal("outside click dismissed the subscription draft")
	}
	tt.Key(0, ui.KeyEscape)
	if v.interactions.addOpen {
		t.Fatal("Escape did not close subscription dialog")
	}
}

func TestSearchHistoryFocusReplaysQueryAndBlurs(t *testing.T) {
	v, next := actionFixture(t)
	v.state.SearchHistory = []string{"a"}
	tt := ui.NewTester(func(c *ui.Context) { v.shell(c, func() {}) }, 1200, 800)
	openSearchPanel(t, tt, v)
	// The article list also holds rows named "a", so reach the history entry
	// through the keyboard rather than an ambiguous label click.
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	next()
	tt.Frame()
	if v.query != "a" || len(v.items) != 1 || v.items[0].Title != "a" {
		t.Fatal("history selection did not run the real search")
	}
	if tt.Focused(v.text("toolbar.search.placeholder")) || v.interactions.historyOpen {
		t.Fatal("history selection did not exit the search dropdown")
	}
}

func TestSidebarMotionPreservesPreferenceAcrossRapidToggles(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		v := &runtimeView{settings: store.Settings{Language: "en"}, sidebar: 260, list: 380}
		v.state.SidebarWidth, v.state.ListWidth = 260, 380
		tt := ui.NewTester(v.render, 1200, 800)
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduce, TextScale: 1})
		v.state.SidebarCollapsed = true
		tt.Frame()
		tt.Advance(80 * time.Millisecond)
		v.state.SidebarCollapsed = false
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		if v.sidebar != 260 || v.state.SidebarWidth != 260 {
			t.Fatal("animated width overwrote the preferred sidebar width")
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, v.text("sidebar.allArticles")); !ok {
			t.Fatal("rapid reversal lost the subscription tree")
		}
		v.state.SidebarCollapsed = true
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		if _, ok := tt.AccessByRole(ui.RoleButton, v.text("sidebar.allArticles")); ok {
			t.Fatal("collapsed sidebar remains interactive")
		}
	}
}
