package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestArticleBatchMenuUsesSystemMenuAndDisablesEmptyActions(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run(fmt.Sprintf("empty=%t", empty), func(t *testing.T) {
			v, next := actionFixture(t)
			if empty {
				v.items = nil
			}
			tt := ui.NewTester(v.articleList, 380, 500)
			trigger := v.text("native.articleActions")
			if err := tt.Click(trigger); err != nil {
				t.Fatal(err)
			}
			label := v.text("article.actions.markAllRead")
			if !slices.Equal(tt.Menu(), []string{label, v.text("article.actions.batchStar")}) {
				t.Fatalf("unexpected batch menu items: %v", tt.Menu())
			}
			if _, ok := tt.AccessByRole(ui.RoleMenuItem, label); ok {
				t.Fatal("batch menu was drawn inside the window")
			}
			if err := tt.ChooseMenuItem(label); (err != nil) != empty {
				t.Fatalf("batch action availability: empty=%t, err=%v", empty, err)
			}
			if empty {
				tt.CloseMenu()
			} else {
				next()
				if v.totalUnread != 0 {
					t.Fatal("batch action did not mark the visible articles read")
				}
			}
			if tt.Menu() != nil || !tt.Focused(trigger) {
				t.Fatal("batch menu did not close or retain trigger focus")
			}
		})
	}
}

func TestArticleFilterUsesSystemMenuAndKeyboardTrigger(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		t.Run(language, func(t *testing.T) {
			v, _ := actionFixture(t)
			v.settings.Language = language
			tt := ui.NewTester(v.articleList, 340, 500)
			tt.Key(0, ui.KeyTab)
			tt.Key(0, ui.KeyDown)
			labels := make([]string, 0, len(articleFilters))
			for _, filter := range articleFilters {
				labels = append(labels, v.text("article.filter."+filter))
			}
			if !slices.Equal(tt.Menu(), labels) {
				t.Fatalf("unexpected filter choices: %v", tt.Menu())
			}
			if _, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, v.text("article.filter.all")); ok {
				t.Fatal("filter menu was drawn inside the window")
			}
			tt.CloseMenu()
			if tt.Menu() != nil || !tt.Focused(v.text("article.filter.unread")) || v.interactions.filter != "unread" {
				t.Fatal("dismissal changed the filter or lost trigger focus")
			}
		})
	}
}
