package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestSidebarFooterLatestTimeAndRefresh(t *testing.T) {
	now := time.Now()
	older, latest := now.Add(-24*time.Hour), now.Add(-2*time.Hour)
	v := &runtimeView{settings: store.Settings{Language: "en"}, feeds: []store.Feed{{LastUpdated: &older}, {}, {LastUpdated: &latest}}}
	var calls int
	v.refreshCurrent = func() { calls++ }
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { v.sidebarFooter(c) }) }, 160, 100)
	if !tt.HasText(v.text("sidebar.lastUpdated") + relativeTime("en", latest, now)) {
		t.Fatal("footer did not choose latest successful update")
	}
	if err := tt.Click(v.text("sidebar.refresh")); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal("footer did not refresh current selection")
	}
	v.refreshing = true
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleStatus, v.text("sidebar.refreshing")); !ok {
		t.Fatal("refresh progress unavailable")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, v.text("sidebar.refresh")); ok {
		t.Fatal("refresh remained clickable while busy")
	}
}

func TestSidebarFooterStaysBelowScrollableTree(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			t.Run(fmt.Sprintf("%s/%g", language, zoom), func(t *testing.T) {
				v, _ := actionFixture(t)
				v.settings.Language = language
				v.sidebar, v.list, v.refreshCurrent = 260, 380, func() {}
				v.feeds = nil
				for i := int64(1); i <= 100; i++ {
					v.feeds = append(v.feeds, store.Feed{ID: i, Title: fmt.Sprintf("Feed %d", i)})
				}
				tt := ui.NewTester(func(c *ui.Context) { c.SetZoom(zoom); v.render(c) }, 800, 600)
				bounds, ok := tt.Find(v.text("sidebar.refresh"))
				if !ok || bounds.W <= 0 || bounds.Y < 540 || bounds.Y+bounds.H > 600.5 || bounds.X+bounds.W > 260*zoom+0.5 {
					t.Fatalf("footer scrolled out of viewport: %+v", bounds)
				}
			})
		}
	}
}
