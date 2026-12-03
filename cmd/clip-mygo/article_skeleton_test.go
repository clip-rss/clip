package main

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestArticleSkeletonMotionAndCompletion(t *testing.T) {
	for _, test := range []struct{ app, system bool }{{}, {app: true}, {system: true}, {app: true, system: true}} {
		t.Run(fmt.Sprint(test), func(t *testing.T) {
			reduce := test.app || test.system
			v := &runtimeView{settings: store.Settings{Language: "en", ReduceMotion: test.app}, listLoading: true}
			tt := ui.NewTester(v.articleList, 240, 300)
			tt.SetPreferences(ui.Preferences{ReduceMotion: test.system, TextScale: 1})
			tt.Frame()
			node, ok := tt.AccessByRole(ui.RoleStatus, v.text("native.loading"))
			if !ok || !node.Busy || node.Bounds.Y < 40 || node.Bounds.Y+node.Bounds.H > 300 {
				t.Fatalf("invalid skeleton status: %+v", node)
			}
			before := append([]byte(nil), tt.Image().Pix...)
			tt.Advance(400 * time.Millisecond)
			equal := bytes.Equal(before, tt.Image().Pix)
			if equal != reduce {
				t.Fatalf("shimmer unchanged=%t with reduced motion=%t", equal, reduce)
			}
			v.listLoading = false
			v.items = []store.Item{{ID: 1, Title: "Loaded result"}}
			tt.Frame()
			if _, ok := tt.AccessByRole(ui.RoleStatus, v.text("native.loading")); ok {
				t.Fatal("completed load retained skeleton status")
			}
			if row, ok := tt.AccessByRole(ui.RoleButton, "Loaded result"); !ok || row.Disabled {
				t.Fatal("completed result is missing or disabled")
			}
		})
	}
}

func TestSkeletonDoesNotStretchSiblingReader(t *testing.T) {
	v, _ := actionFixture(t)
	v.items = nil
	v.sidebar, v.list = 260, 380
	v.state.SidebarWidth, v.state.ListWidth = 260, 380
	tt := ui.NewTester(func(c *ui.Context) { v.shell(c, func() {}) }, 800, 600)
	before, ok := tt.Find(v.text("reader.empty"))
	if !ok {
		t.Fatal("reader empty missing")
	}
	v.listLoading = true
	tt.Frame()
	after, ok := tt.Find(v.text("reader.empty"))
	if !ok || after != before {
		t.Fatalf("loading skeleton stretched reader: %+v -> %+v", before, after)
	}
}
