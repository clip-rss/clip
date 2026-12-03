package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestTreeDialogsKeepActionsReachableWithLongContent(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			for _, kind := range []string{"editFeed", "deleteCategory", "info"} {
				t.Run(fmt.Sprintf("%s/%g/%s", language, zoom, kind), func(t *testing.T) {
					message := strings.Repeat("Long upstream failure / 很长的错误信息 ", 200)
					v := &runtimeView{settings: store.Settings{Language: language}, feeds: []store.Feed{{ID: 1, Title: message, Description: message, LastError: &message}}}
					v.treeEdit = treeEditor{open: true, kind: kind, id: 1, name: message, failure: message}
					tt := ui.NewTester(func(c *ui.Context) { c.SetZoom(zoom); v.treeEditorDialog(c) }, 800, 600)
					labels := []string{v.text("native.cancel"), v.text("native.confirm")}
					if kind == "info" {
						labels = []string{v.text("reader.lightbox.close")}
					}
					for _, label := range labels {
						bounds, ok := tt.Find(label)
						if !ok || bounds.W <= 0 || bounds.H <= 0 || bounds.Y < 0 || bounds.Y+bounds.H > 600.5 || bounds.X < 0 || bounds.X+bounds.W > 800.5 {
							t.Fatalf("action %s inaccessible: %+v", label, bounds)
						}
					}
					if err := tt.Click(labels[0]); err != nil {
						t.Fatal(err)
					}
					if v.treeEdit.open {
						t.Fatal("long body prevented cancel/close")
					}
				})
			}
		}
	}
}
