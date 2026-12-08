package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTreeConfirmationEnterCancelsWithoutChangingData(t *testing.T) {
	for _, kind := range []string{"deleteFeed", "deleteCategory", "deleteFeeds", "cleanFeed"} {
		t.Run(kind, func(t *testing.T) {
			v, next := actionFixture(t)
			category, err := v.services.Business.Categories.AddCategory("Protected folder", 0)
			if err != nil {
				t.Fatal(err)
			}
			v.reloadBusinessState()
			next()
			id := v.feeds[0].ID
			v.treeEdit = treeEditor{open: true, kind: kind, id: id, name: "Protected", ids: []int64{id}}
			if kind == "deleteCategory" {
				v.treeEdit.id = category.ID
			}
			tt := ui.NewTester(v.treeEditorDialog, 800, 600)
			if !tt.Focused(v.text("native.cancel")) {
				t.Fatal("confirmation did not focus cancel")
			}
			tt.Key(0, ui.KeyEnter)
			if v.treeEdit.open {
				t.Fatal("Enter did not cancel confirmation")
			}
			if _, err := v.services.Business.Feeds.GetFeed(id); err != nil {
				t.Fatal("initial Enter deleted feed")
			}
			if _, err := v.services.Store.GetCategory(category.ID); err != nil {
				t.Fatal("initial Enter deleted category")
			}
			items, err := v.services.Business.Items.ListItems(id, 2000, 0)
			if err != nil || len(items) != 2 {
				t.Fatal("initial Enter changed articles")
			}
		})
	}
}
