package main

import (
	"strings"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestShellFeedbackDoesNotMoveArticleHitTargets(t *testing.T) {
	v := &runtimeView{state: clipruntime.UIState{SidebarWidth: 260, ListWidth: 380}, sidebar: 260, list: 380,
		settings: store.Settings{Language: "en"}, items: []store.Item{{ID: 1, Title: "Stable article"}}}
	tt := ui.NewTester(func(c *ui.Context) {
		v.shell(c, func() {})
	}, 800, 600)
	before, ok := tt.AccessByRole(ui.RoleButton, "Stable article")
	if !ok {
		t.Fatal("missing article hit target")
	}
	v.showMessage("article.searchResult", map[string]string{"count": "1"})
	tt.Frame()
	if tt.HasText("1 articles found") {
		t.Fatal("query completion added a second permanent result count")
	}
	v.status = strings.Repeat("Detailed failure ", 100)
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	after, ok := tt.AccessByRole(ui.RoleButton, "Stable article")
	if !ok || before.Bounds != after.Bounds {
		t.Fatalf("feedback moved the article hit target: before=%+v after=%+v", before.Bounds, after.Bounds)
	}
	if _, ok := tt.AccessByRole(ui.RoleAlert, v.status); !ok {
		t.Fatal("floating error lost the full accessible message")
	}
	if err := tt.Click(v.text("reader.lightbox.close")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(150 * time.Millisecond)
	if _, ok := tt.AccessByRole(ui.RoleAlert, v.status); ok {
		t.Fatal("dismissed error toast remained actionable")
	}
	tt.Advance(time.Second)
	if _, ok := tt.AccessByRole(ui.RoleAlert, v.status); ok {
		t.Fatal("unchanged error automatically reopened after dismissal")
	}
}

func TestArticleListFeedbackStates(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		t.Run(language, func(t *testing.T) {
			view := &runtimeView{
				state:   clipruntime.UIState{SidebarWidth: 260, ListWidth: 380},
				sidebar: 260, list: 380,
				settings: store.Settings{Language: language},
			}
			tt := ui.NewTester(view.render, 1200, 800)
			if !tt.HasText(view.text("article.empty.noArticles")) || !tt.HasText(view.text("reader.empty")) {
				t.Fatal("initial empty list and reader feedback missing")
			}
			view.listLoading = true
			tt.Frame()
			if !tt.HasText(view.text("native.loading")) || tt.HasText(view.text("article.empty.noArticles")) {
				t.Fatal("loading and empty states overlap")
			}
			view.listLoading, view.listError = false, "fixture query failure"
			tt.Frame()
			if !tt.HasText(view.listError) || !tt.HasText(view.text("settings.fonts.retry")) || tt.HasText(view.text("native.loading")) {
				t.Fatal("failed query did not expose error and retry")
			}
		})
	}
}

func TestLongShellAndListErrorsKeepRetryAndArticlesReachable(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		failure := strings.Repeat("长错误 / Detailed remote connection failure: ", 200)
		view := &runtimeView{state: clipruntime.UIState{SidebarWidth: 260, ListWidth: 380}, sidebar: 260, list: 380,
			settings: store.Settings{Language: language}, status: failure, listError: failure,
			items: []store.Item{{ID: 1, Title: "Article still reachable"}}}
		tt := ui.NewTester(view.render, 800, 600)
		retry, ok := tt.AccessByRole(ui.RoleButton, view.text("settings.fonts.retry"))
		if !ok || retry.Bounds.Y+retry.Bounds.H > 600 {
			t.Fatalf("%s retry pushed out by long error: %+v", language, retry.Bounds)
		}
		row, ok := tt.AccessByRole(ui.RoleButton, "Article still reachable")
		if !ok || row.Bounds.Y+row.Bounds.H > 600 || row.Bounds.H < 80 {
			t.Fatalf("%s article squeezed by long error: %+v", language, row.Bounds)
		}
		if _, ok := tt.AccessByRole(ui.RoleAlert, failure); !ok {
			t.Fatal("full error no longer exposed to accessibility")
		}
	}
}

func TestPendingScopeCannotSelectStaleArticle(t *testing.T) {
	v, next := actionFixture(t)
	v.search()
	next()
	old := v.items[0]
	v.selectScope(0, -1) // no failed feeds: this scope will return an empty list.
	if !v.listLoading {
		t.Fatal("scope search did not enter loading state")
	}
	tt := ui.NewTester(v.articleList, 380, 600)
	row, ok := tt.AccessByRole(ui.RoleButton, old.Title)
	if !ok {
		t.Fatal("retained row missing during refresh")
	}
	tt.ClickAt(row.Bounds.X+20, row.Bounds.Y+40)
	if v.selected != nil || v.selectionLoading {
		t.Fatal("pending scope allowed selecting stale article")
	}
	next()
	tt.Frame()
	if len(v.items) != 0 || !tt.HasText(v.emptyArticlesText()) {
		t.Fatal("completed scope did not replace stale list with its empty state")
	}
	v.items = []store.Item{old}
	v.listError = "query failed"
	tt.Frame()
	row, _ = tt.AccessByRole(ui.RoleButton, old.Title)
	tt.ClickAt(row.Bounds.X+20, row.Bounds.Y+40)
	if v.selected != nil || v.selectionLoading {
		t.Fatal("failed query allowed selecting stale article")
	}
}
