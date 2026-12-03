package main

import (
	"strconv"
	"strings"
	"testing"

	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestLongSearchEmptyFeedbackFitsNarrowList(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			v := &runtimeView{settings: store.Settings{Language: language}, query: strings.Repeat("Long unmatched query / 中文 ", 50)}
			tt := ui.NewTester(func(c *ui.Context) { c.SetZoom(zoom); v.articleList(c) }, 240, 600)
			node, ok := tt.AccessByRole(ui.RoleStatus, v.emptyArticlesText())
			r := node.Bounds
			if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.X+r.W > 240.5 || r.Y < 40*zoom || r.Y+r.H > 600 {
				t.Fatalf("empty feedback clipped: language=%s zoom=%g bounds=%+v", language, zoom, r)
			}
			if r.H > 80*zoom {
				t.Fatalf("long query displaced empty illustration: %+v", r)
			}
		}
	}
}

func TestSearchHeaderCountsOnlyCompletedResultsAndRestoresControls(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		v := &runtimeView{settings: store.Settings{Language: language}, query: "fixture", items: []store.Item{{ID: 1}, {ID: 2}}}
		tt := ui.NewTester(v.articleList, 240, 600)
		countText := func(count int) string {
			return i18n.Text(language, "article.searchResult", map[string]string{"count": strconv.Itoa(count)})
		}
		if _, ok := tt.AccessByRole(ui.RoleStatus, countText(2)); !ok {
			t.Fatal("completed result count missing")
		}
		if _, ok := tt.Find(v.text("native.articleActions")); ok {
			t.Fatal("search retains normal header actions")
		}
		v.listLoading = true
		tt.Frame()
		if tt.HasText(countText(2)) || !tt.HasText(v.text("native.loading")) {
			t.Fatal("pending query reports stale result count")
		}
		v.listLoading, v.listError = false, "Query failed"
		tt.Frame()
		if tt.HasText(countText(2)) {
			t.Fatal("failed query reports stale result count")
		}
		if _, ok := tt.AccessByRole(ui.RoleAlert, v.listError); !ok {
			t.Fatal("query failure not accessible")
		}
		v.listError, v.items = "", nil
		tt.Frame()
		if !tt.HasText(countText(0)) || !tt.HasText(v.emptyArticlesText()) {
			t.Fatal("empty search count or message missing")
		}
		v.query = " "
		tt.Frame()
		if tt.HasText(countText(0)) {
			t.Fatal("blank query retains search header")
		}
		if _, ok := tt.Find(v.text("native.articleActions")); !ok {
			t.Fatal("clearing search did not restore normal actions")
		}
	}
}

func TestArticleEmptyStatesAndScopeRemainSpecific(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, theme := range []string{"light", "dark"} {
			v := &runtimeView{settings: store.Settings{Language: language, Theme: theme}, feeds: []store.Feed{{ID: 1, Title: "Scoped feed"}}, categories: []store.Category{{ID: 2, Name: "Scoped category"}}}
			tt := ui.NewTester(func(c *ui.Context) { colors := shellTheme(theme, false); c.SetTheme(&colors); v.articleList(c) }, 380, 600)
			for _, filter := range []string{"all", "unread", "read", "starred", "hasNote", "today"} {
				v.interactions.filter = filter
				tt.Frame()
				if _, ok := tt.AccessByRole(ui.RoleStatus, v.emptyArticlesText()); !ok {
					t.Fatalf("empty state not exposed: %s/%s/%s", language, theme, filter)
				}
			}
			v.feedID = 1
			tt.Frame()
			// The list column's own toolbar now shows the active scope title.
			if v.articleScope() != "Scoped feed" || !tt.HasText("Scoped feed") {
				t.Fatal("feed scope missing")
			}
			v.feedID, v.categoryID = 0, 2
			tt.Frame()
			if v.articleScope() != "Scoped category" || !tt.HasText("Scoped category") || tt.HasText("Scoped feed") {
				t.Fatal("scope did not follow category")
			}
			node, ok := tt.AccessByRole(ui.RoleMenuButton, v.text("article.filter.today"))
			if !ok || node.Description != "Scoped category" {
				t.Fatalf("scope lost from filter accessibility: %+v", node)
			}
			v.query = "unmatched query"
			tt.Frame()
			if !tt.HasText(v.emptyArticlesText()) {
				t.Fatal("search empty state missing")
			}
		}
	}
}

func TestArticleStatusIconsKeepWholeRowAccessible(t *testing.T) {
	v := &runtimeView{settings: store.Settings{Language: "en"}, items: []store.Item{{ID: 1, Title: "Marked article", IsStarred: true, Note: "A note"}}}
	tt := ui.NewTester(v.articleList, 240, 600)
	row, ok := tt.AccessByRole(ui.RoleButton, "Marked article")
	if !ok || row.Bounds.W > 240 || row.Bounds.H < 80 {
		t.Fatal("status icons disrupted article hit area")
	}
	for _, label := range []string{v.text("article.filter.starred"), v.text("note.title")} {
		bounds, ok := tt.Find(label)
		if !ok || bounds.W <= 0 || bounds.X+bounds.W > row.Bounds.X+row.Bounds.W {
			t.Fatalf("status %s outside row: %+v", label, bounds)
		}
	}
}

func TestArticleRowsAlignAtTopAndReaderEmptyIsCentered(t *testing.T) {
	v := &runtimeView{settings: store.Settings{Language: "en"}, items: []store.Item{{ID: 1, Title: "No summary"}, {ID: 2, Title: "With summary", Summary: "Two-line summary to inspect stable alignment"}}}
	tt := ui.NewTester(v.articleList, 380, 600)
	for _, item := range v.items {
		row, rowOK := tt.AccessByRole(ui.RoleButton, item.Title)
		if !rowOK || row.Bounds.H != 88 {
			t.Fatalf("article no longer matches 88 DIP baseline: row=%+v", row.Bounds)
		}
	}
	row, _ := tt.AccessByRole(ui.RoleButton, v.items[0].Title)
	metadata, ok := tt.Find(v.text("time.never"))
	if !ok || metadata.Y > row.Bounds.Y+40 {
		t.Fatalf("short article is vertically centered instead of top aligned: row=%+v metadata=%+v", row.Bounds, metadata)
	}
	reader := ui.NewTester(v.readerPane, 500, 400)
	empty, ok := reader.AccessByRole(ui.RoleText, v.text("reader.empty"))
	// The prompt centers in the room below the reader toolbar.
	want := (400 + readerToolbarHeight) / 2
	center := empty.Bounds.Y + empty.Bounds.H/2
	if !ok || center < want-1 || center > want+1 {
		t.Fatalf("empty reader prompt not centered below the toolbar: %+v want %g", empty.Bounds, want)
	}
}

func TestReaderEmptyStaysCenteredAndUnclippedInNarrowPane(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			for _, width := range []int{158, 300, 500} {
				v := &runtimeView{settings: store.Settings{Language: language}}
				tt := ui.NewTester(func(c *ui.Context) { c.SetZoom(zoom); v.readerPane(c) }, width, 400)
				node, ok := tt.AccessByRole(ui.RoleText, v.text("reader.empty"))
				r := node.Bounds
				if !ok || r.W <= 0 || r.H <= 0 || r.X < -0.5 || r.X+r.W > float32(width)+0.5 || r.Y < 0 || r.Y+r.H > 400 {
					t.Fatalf("empty clipped: language=%s zoom=%g width=%d bounds=%+v", language, zoom, width, r)
				}
				// Center of the pane below the reader toolbar, in device pixels.
				want := float32(200) + readerToolbarHeight*zoom/2
				if center := r.Y + r.H/2; center < want-1.5 || center > want+1.5 {
					t.Fatalf("empty not vertically centered below the toolbar: %+v want %g", r, want)
				}
				if language == "zh" && zoom == 1 && width == 158 && r.H > 26 {
					t.Fatalf("baseline Chinese empty wraps unnecessarily: %+v", r)
				}
			}
		}
	}
}
