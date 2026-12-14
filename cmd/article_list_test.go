package main

import (
	"fmt"
	"image"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestArticleScopeTooltipOnlyAppearsOverTitle(t *testing.T) {
	const scope = "My Feed"
	view := &runtimeView{
		settings: store.Settings{Language: "en"},
		feedID:   1,
		feeds:    []store.Feed{{ID: 1, Title: scope}},
	}
	view.interactions.filter = "unread"
	tt := ui.NewTester(view.articleList, 420, 200)
	title, titleOK := tt.Find(scope)
	filter, filterOK := tt.AccessByRole(ui.RoleMenuButton, view.text("article.filter.unread"))
	if !titleOK || !filterOK {
		t.Fatal("source title or filter not rendered")
	}
	for _, test := range []struct {
		name    string
		x, y    float32
		wantTip bool
	}{
		{name: "title", x: title.X + title.W/2, y: title.Y + title.H/2, wantTip: true},
		{name: "filter", x: filter.Bounds.X + filter.Bounds.W/2, y: filter.Bounds.Y + filter.Bounds.H/2},
		{name: "empty space", x: filter.Bounds.X - 16, y: title.Y + title.H/2},
	} {
		t.Run(test.name, func(t *testing.T) {
			tt.Move(test.x, test.y)
			tt.Advance(700 * time.Millisecond)
			if got := slices.ContainsFunc(tt.AccessAll(), func(node ui.AccessInfo) bool { return node.Role == ui.RoleTooltip }); got != test.wantTip {
				t.Fatalf("tooltip visible = %t, want %t", got, test.wantTip)
			}
		})
	}
}

func TestArticleFilterIconAndLabelShareMenuButton(t *testing.T) {
	view := &runtimeView{settings: store.Settings{Language: "en", LiquidGlass: true}}
	view.interactions.filter = "unread"
	tt := ui.NewTester(view.articleList, 350, 200)
	label := view.text("article.filter.unread")
	filter, ok := tt.AccessByRole(ui.RoleMenuButton, label)
	bounds := filter.Bounds
	if !ok || bounds.H != toolbarButtonSize || bounds.W <= bounds.H || !tt.HasText(label) {
		t.Fatalf("filter does not have one labeled capsule: %+v", filter)
	}
	for _, press := range []struct {
		name string
		x    float32
	}{
		{name: "icon", x: bounds.X + 18},
		{name: "label", x: bounds.X + bounds.W - 22},
	} {
		t.Run(press.name, func(t *testing.T) {
			tt.ClickAt(press.x, bounds.Y+bounds.H/2)
			if tt.Menu() == nil {
				t.Fatalf("pressing the %s did not open the filter menu", press.name)
			}
			tt.CloseMenu()
		})
	}
}

func TestArticleListVirtualizesAndCanReachLastRow(t *testing.T) {
	v := &runtimeView{settings: store.Settings{Language: "en", LiquidGlass: true}}
	for i := 0; i < 2000; i++ {
		v.items = append(v.items, store.Item{ID: int64(i + 1), Title: fmt.Sprintf("Article %04d", i), Summary: "Variable height summary", PublishedAt: time.Unix(int64(2000-i), 0)})
	}
	tt := ui.NewTester(v.articleList, 380, 600)
	if !tt.HasText("Article 0000") || tt.HasText("Article 1999") {
		t.Fatal("list did not limit its initial rendering to visible rows")
	}
	v.articleListState.ScrollToEnd()
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if !tt.HasText("Article 1999") {
		t.Fatal("last query result is unreachable")
	}
	if tt.HasText("Article 0000") {
		t.Fatal("offscreen rows remained rendered")
	}
}

func TestArticleListProgressiveBlurTracksScrollAndPreservesToolbar(t *testing.T) {
	for _, test := range []struct {
		name, theme                   string
		glass, reduce, contrast, blur bool
	}{
		{name: "light", theme: "light", glass: true, blur: true},
		{name: "dark", theme: "dark", glass: true, blur: true},
		{name: "glass-disabled", theme: "light"},
		{name: "reduce-transparency", theme: "light", glass: true, reduce: true},
		{name: "high-contrast", theme: "dark", glass: true, contrast: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			view := &runtimeView{settings: store.Settings{Language: "zh", LiquidGlass: test.glass}}
			view.interactions.filter = "unread"
			view.feeds = []store.Feed{{ID: 1, Title: "技术与设计"}}
			titles := []string{"为阅读留一点空间", "今天值得关注的故事", "给每周阅读留一个位置", "重新发现常用工具", "记录生活里的小细节", "从列表里拾起一个灵感"}
			for index := range 18 {
				view.items = append(view.items, store.Item{ID: int64(index + 1), FeedID: 1,
					Title:       fmt.Sprintf("%02d · %s", index+1, titles[index%len(titles)]),
					Summary:     "把想读的文章放在一起，随时回来接着读。用一份简单的订阅列表整理信息。",
					PublishedAt: time.Unix(int64(18-index), 0)})
			}
			theme := shellTheme(test.theme, false)
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(&theme); view.articleList(c) }, 420, 420)
			tt.SetPreferences(ui.Preferences{ReduceTransparency: test.reduce, HighContrast: test.contrast, TextScale: 1})
			filterLabel := view.text("article.filter.unread")
			filter, hasFilter := tt.AccessByRole(ui.RoleMenuButton, filterLabel)
			first, hasFirst := tt.AccessByRole(ui.RoleButton, view.items[0].Title)
			if !hasFilter || !hasFirst || first.Bounds.Y != shellToolbarHeight {
				t.Fatalf("toolbar or initial list position changed: filter=%+v first=%+v", filter.Bounds, first.Bounds)
			}
			before := tt.Image()
			tt.Scroll(130, 260, 0, 112)
			tt.Advance(200 * time.Millisecond)
			if current, ok := tt.AccessByRole(ui.RoleMenuButton, filterLabel); !ok || current.Bounds != filter.Bounds {
				t.Fatalf("filter moved on scroll: before=%+v after=%+v", filter.Bounds, current.Bounds)
			}
			// v0.11 reports an element's visible box, clipped by its scroll
			// container: a row scrolled out of view keeps its old Y with a zero
			// height. Only an unchanged visible row means the list did not
			// scroll.
			if current, ok := tt.AccessByRole(ui.RoleButton, view.items[0].Title); ok && current.Bounds.H > 0 && current.Bounds.Y >= first.Bounds.Y {
				t.Fatal("article list did not scroll")
			}
			after := tt.Image()
			if changed := toolbarBlurRegionChanged(before, after, image.Rect(110, 3, 245, int(shellToolbarHeight)-1)); changed != test.blur {
				t.Fatalf("scroll changed toolbar backdrop=%t, want %t", changed, test.blur)
			}
			if directory := os.Getenv("CLIP_ARTICLE_BLUR_REVIEW_IMAGES"); directory != "" && test.blur {
				writeToolbarBlurPreview(t, directory, test.name, theme.Border, before, after)
			}
			tt.Key(0, ui.KeyTab)
			if !tt.Focused(filterLabel) {
				t.Fatal("toolbar no longer comes first in keyboard navigation")
			}
			if err := tt.Click(filterLabel); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem(view.text("article.filter.all")); err != nil || view.interactions.filter != "all" {
				t.Fatalf("overlay blocked the article filter: %v", err)
			}
		})
	}
}

func TestArticleListBackToTopAppearsOnScrollAndGlidesHome(t *testing.T) {
	view := &runtimeView{settings: store.Settings{Language: "en", LiquidGlass: true}}
	for i := 0; i < 40; i++ {
		view.items = append(view.items, store.Item{ID: int64(i + 1), Title: fmt.Sprintf("Article %04d", i),
			Summary: "Variable height summary", PublishedAt: time.Unix(int64(40-i), 0)})
	}
	tt := ui.NewTester(view.articleList, 380, 600)
	label := view.text("native.backToTop")
	if _, ok := tt.AccessByRole(ui.RoleButton, label); ok {
		t.Fatal("back-to-top button shown at the top of the list")
	}
	tt.Scroll(190, 400, 0, 900)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if view.articleScroll.Y < articleBackToTopOffset {
		t.Fatalf("list scrolled to %v DIP, want at least %v", view.articleScroll.Y, articleBackToTopOffset)
	}
	button, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatal("back-to-top button missing after scrolling")
	}
	if right, bottom := 380-button.Bounds.X-button.Bounds.W, 600-button.Bounds.Y-button.Bounds.H; right != 16 || bottom != 16 {
		t.Fatalf("button is %v/%v DIP from the bottom-right, want 16/16: %+v", right, bottom, button.Bounds)
	}
	x, y := button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2
	tt.Move(x, y)
	tt.Advance(700 * time.Millisecond)
	if !slices.ContainsFunc(tt.AccessAll(), func(node ui.AccessInfo) bool { return node.Role == ui.RoleTooltip }) {
		t.Fatal("hovering the back-to-top button shows no tooltip")
	}
	tt.ClickAt(x, y)
	for i := 0; i < 90; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if view.articleScroll.Y > 1 {
		t.Fatalf("list rests at %v DIP after returning to the top", view.articleScroll.Y)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, label); ok {
		t.Fatal("back-to-top button stayed after returning to the top")
	}
}

func TestArticleSortPreservesResultsAndStableTies(t *testing.T) {
	v := &runtimeView{items: []store.Item{
		{ID: 1, PublishedAt: time.Unix(1, 0)},
		{ID: 2, PublishedAt: time.Unix(3, 0)},
		{ID: 3, PublishedAt: time.Unix(3, 0)},
	}}
	newest := v.sortedItems()
	if newest[0].ID != 2 || newest[1].ID != 3 || newest[2].ID != 1 {
		t.Fatal("incorrect descending order")
	}
	v.interactions.oldestFirst = true
	oldest := v.sortedItems()
	if oldest[0].ID != 1 || oldest[1].ID != 2 || oldest[2].ID != 3 {
		t.Fatal("incorrect ascending order")
	}
	if v.items[0].ID != 1 {
		t.Fatal("sorting mutated query results")
	}
	read := time.Unix(10, 0)
	v.items[0].ReadAt = &read
	v.interactions.filter, v.interactions.oldestFirst = "read", false
	if v.sortedItems()[0].ID != 1 {
		t.Fatal("read view did not sort by read timestamp")
	}
}
