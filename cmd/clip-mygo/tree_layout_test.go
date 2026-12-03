package main

import (
	"strings"
	"testing"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestFeedNameAndUnreadBadgeFitNarrowSidebar(t *testing.T) {
	for _, width := range []int{160, 260} {
		for _, language := range []string{"zh", "zh-TW", "en"} {
			feed := store.Feed{ID: 1, Title: strings.Repeat("很长的订阅名称 Long subscription ", 6)}
			v := &runtimeView{settings: store.Settings{Language: language}, unread: map[int64]int{1: 123456}, feedID: 1}
			tt := ui.NewTester(func(c *ui.Context) { v.feedRow(c, feed, 1) }, width, 100)
			button, ok := tt.AccessByRole(ui.RoleButton, feed.Title)
			if !ok || !button.Checked || button.Bounds.X+button.Bounds.W > float32(width)+0.5 {
				t.Fatalf("width=%d language=%s long feed button is invalid: %+v", width, language, button)
			}
			badge, ok := tt.Find("999+")
			if !ok || badge.W < 20 || badge.X+badge.W > float32(width)+0.5 || badge.Y+badge.H > 32.5 {
				t.Fatalf("width=%d language=%s unread count clipped: %+v", width, language, badge)
			}
		}
	}
}

func TestFeedStatusIconsStayInsideNarrowRow(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, width := range []int{160, 260} {
			failure := strings.Repeat("无法连接 Connection failed ", 20)
			feed := store.Feed{ID: 1, Title: strings.Repeat("订阅 Feed ", 10), Status: "paused", ErrorCount: 1, LastError: &failure}
			v := &runtimeView{settings: store.Settings{Language: language}, unread: map[int64]int{1: 123456}, refreshingFeeds: map[int64]bool{1: true}}
			tt := ui.NewTester(func(c *ui.Context) { v.feedRow(c, feed, 0) }, width, 100)
			row, ok := tt.AccessByRole(ui.RoleButton, feed.Title)
			if !ok {
				t.Fatal("feed hit area missing")
			}
			for _, label := range []string{failure, v.text("sidebar.contextMenu.resume"), v.text("sidebar.refreshing"), "999+"} {
				bounds, ok := tt.Find(label)
				if !ok || bounds.W <= 0 || bounds.X < row.Bounds.X || bounds.X+bounds.W > row.Bounds.X+row.Bounds.W+0.5 || bounds.Y+bounds.H > row.Bounds.Y+row.Bounds.H+0.5 {
					t.Fatalf("%s/%d status clipped: %q %+v, row %+v", language, width, label, bounds, row.Bounds)
				}
			}
		}
	}
}

func TestUnreadRetentionWarningUsesEightyPercentThreshold(t *testing.T) {
	for _, sample := range []struct {
		count, limit int
		want         bool
	}{
		{79, 100, false},
		{80, 100, true},
		{100, 100, true},
		{200, 100, true},
		{200, 0, false},
		{200, -1, false},
	} {
		if got := unreadNearLimit(sample.count, sample.limit); got != sample.want {
			t.Fatalf("count=%d limit=%d: near=%v want=%v", sample.count, sample.limit, got, sample.want)
		}
	}
}

func TestUnreadBadgePrefixesExclamationNearLimit(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		feed := store.Feed{ID: 1, Title: "Feed", MaxItems: 100}
		v := &runtimeView{settings: store.Settings{Language: language}, unread: map[int64]int{1: 80}}
		tt := ui.NewTester(func(c *ui.Context) { v.feedRow(c, feed, 0) }, 260, 60)
		if _, ok := tt.Find("! 80"); !ok {
			t.Fatalf("%s: near-limit badge is missing the exclamation mark", language)
		}
		v.unread[1] = 79
		tt = ui.NewTester(func(c *ui.Context) { v.feedRow(c, feed, 0) }, 260, 60)
		if _, ok := tt.Find("79"); !ok {
			t.Fatalf("%s: badge below the threshold should stay unmarked", language)
		}
	}
}

func TestCategoryRetentionLoadIncludesDescendantsAndExcludesUnlimitedCapacity(t *testing.T) {
	parent, child, other := int64(1), int64(2), int64(3)
	failure := "Unavailable"
	v := &runtimeView{
		categories: []store.Category{{ID: parent}, {ID: child, ParentID: &parent}, {ID: other}},
		feeds: []store.Feed{
			{ID: 1, CategoryID: &parent, MaxItems: 100, Status: "paused"},
			{ID: 2, CategoryID: &child, MaxItems: 100, Status: "error", ErrorCount: 1, LastError: &failure},
			{ID: 3, CategoryID: &child, MaxItems: 0},
			{ID: 4, CategoryID: &child, MaxItems: -1},
			{ID: 5, CategoryID: &other, MaxItems: 1},
			{ID: 6, MaxItems: 1},
		},
		unread: map[int64]int{1: 80, 2: 80, 3: 1000, 4: 50, 5: 100, 6: 100},
	}
	total, capped, capacity := v.categoryUnread(parent)
	if total != 1210 || capped != 160 || capacity != 200 {
		t.Fatalf("wrong aggregate: total=%d capped=%d capacity=%d", total, capped, capacity)
	}
	if !unreadNearLimit(capped, capacity) {
		t.Fatal("unlimited source incorrectly pushed folder load below the warning threshold")
	}
	// Collapsing descendants changes visibility, not the aggregate.
	v.state.CollapsedCategories = map[int64]bool{parent: true, child: true}
	if got, _, _ := v.categoryUnread(parent); got != total {
		t.Fatal("collapsed category lost descendant count")
	}
	v.unread[2] = 120
	_, capped, capacity = v.categoryUnread(parent)
	if !unreadNearLimit(capped, capacity) {
		t.Fatal("full aggregate did not reach the warning threshold")
	}
	if total, capped, capacity := v.categoryUnread(999); total != 0 || capped != 0 || capacity != 0 {
		t.Fatal("empty category acquired unrelated counts")
	}
}
