package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestInlineRenameSubmitCancelAndBlur(t *testing.T) {
	for _, action := range []string{"enter", "escape", "blur", "empty"} {
		t.Run(action, func(t *testing.T) {
			v, next := actionFixture(t)
			id := v.feeds[0].ID
			v.editTree("feed", id, 0)
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Children(func() {
					v.feedTree(c)
					ui.Button(c, "Destination")
				})
			}, 300, 600)
			if !tt.Focused(v.text("sidebar.contextMenu.rename")) {
				t.Fatal("inline input did not receive focus")
			}
			tt.Type(" Renamed feed ")
			switch action {
			case "enter":
				tt.Key(0, ui.KeyEnter)
			case "escape":
				tt.Key(0, ui.KeyEscape)
			case "empty":
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type("   ")
				tt.Key(0, ui.KeyEnter)
			case "blur":
				if err := tt.Click("Destination"); err != nil {
					t.Fatal(err)
				}
			}
			if action == "enter" || action == "blur" {
				next()
			}
			tt.Frame()
			feed, err := v.services.Business.Feeds.GetFeed(id)
			if err != nil {
				t.Fatal(err)
			}
			want := "Renamed feed"
			if action == "escape" || action == "empty" {
				want = "Feed"
			}
			if feed.Title != want || v.treeEdit.open {
				t.Fatalf("action %s: title=%q open=%v failure=%s", action, feed.Title, v.treeEdit.open, v.treeEdit.failure)
			}
			if action == "blur" && !tt.Focused("Destination") {
				t.Fatal("blur stole destination focus")
			}
			if action != "blur" && !tt.Focused(want) {
				t.Fatal("keyboard completion did not restore row focus")
			}
		})
	}
}

func TestInlineNewCategoryLongNameAndZoom(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			for _, nested := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%g/nested=%v", language, zoom, nested), func(t *testing.T) {
					v, next := actionFixture(t)
					v.settings.Language = language
					var parentID int64
					if nested {
						parent, err := v.services.Business.Categories.AddCategory("Parent", 0)
						if err != nil {
							t.Fatal(err)
						}
						parentID = parent.ID
						v.reloadBusinessState()
						next()
						v.state.CollapsedCategories = map[int64]bool{parentID: true}
					}
					v.editTree("new", 0, parentID)
					tt := ui.NewTester(func(c *ui.Context) {
						c.SetZoom(zoom)
						ui.Column(c).Fill().Children(func() { v.feedTree(c) })
						v.treeEditorDialog(c)
					}, 260, 600)
					name := strings.Repeat("长名称 Long name ", 20)
					tt.Type(name)
					bounds, ok := tt.Find(v.text("sidebar.contextMenu.rename"))
					if !ok || bounds.W <= 0 || bounds.X < 0 || bounds.X+bounds.W > 260.5 {
						t.Fatalf("input outside sidebar: %+v", bounds)
					}
					tt.Key(0, ui.KeyEnter)
					next()
					if v.treeEdit.open || len(v.categories) != 1+int(boolInt(nested)) {
						t.Fatalf("creation failed: %s", v.treeEdit.failure)
					}
					var found bool
					for _, category := range v.categories {
						if category.Name == strings.TrimSpace(name) {
							found = true
							if nested && (category.ParentID == nil || *category.ParentID != parentID) {
								t.Fatal("wrong parent")
							}
						}
					}
					if !found {
						t.Fatal("initial selection did not replace default name")
					}
				})
			}
		}
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func TestInlineNewCategoryCancelRestoresHeader(t *testing.T) {
	v, _ := actionFixture(t)
	v.editTree("new", 0, 0)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { v.sidebarToolbar(c); v.feedTree(c) })
	}, 260, 600)
	tt.Type("Never saved")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if v.treeEdit.open || len(v.categories) != 0 || !tt.Focused(v.text("sidebar.addMenu")) {
		t.Fatal("cancel created a category or failed to restore the header focus")
	}
}

func TestInlineNewCategoryThroughAddMenu(t *testing.T) {
	v, next := actionFixture(t)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { v.sidebarToolbar(c); v.feedTree(c) })
	}, 260, 600)
	if err := tt.Click(v.text("sidebar.addMenu")); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(v.text("sidebar.contextMenu.newFolder")); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused(v.text("sidebar.contextMenu.rename")) {
		t.Fatal("menu dismissal stole inline focus")
	}
	tt.Type("From menu")
	tt.Key(0, ui.KeyEnter)
	next()
	tt.Frame()
	if len(v.categories) != 1 || v.categories[0].Name != "From menu" || !tt.Focused(v.text("sidebar.addMenu")) {
		t.Fatal("menu creation lost selection, persistence or focus restoration")
	}
}

func TestInlineFailureRemainsEditableAndRetries(t *testing.T) {
	v, next := actionFixture(t)
	v.editTree("new", 0, 999999)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { v.treeInlineName(c) })
	}, 260, 600)
	tt.Type("Draft")
	tt.Key(0, ui.KeyEnter)
	if !v.treeEdit.open || v.treeEdit.failure == "" || v.treeEdit.name != "Draft" {
		t.Fatal("failed insert did not preserve editable draft and error")
	}
	if _, ok := tt.AccessByRole(ui.RoleAlert, v.treeEdit.failure); !ok {
		t.Fatal("missing accessible failure")
	}
	// Restore the deleted/unavailable parent and edit the draft before retrying.
	v.treeEdit.parent = 0
	tt.Type(" retry")
	if v.treeEdit.failure != "" {
		t.Fatal("editing retained stale failure")
	}
	tt.Key(0, ui.KeyEnter)
	next()
	if v.treeEdit.open || len(v.categories) != 1 || v.categories[0].Name != "Draft retry" {
		t.Fatalf("retry failed: %s", v.treeEdit.failure)
	}
}

func TestSidebarBatchCancelClearsSelection(t *testing.T) {
	v, _ := actionFixture(t)
	v.multiSelect = true
	v.selectedFeeds = map[int64]bool{v.feeds[0].ID: true}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { v.sidebarToolbar(c); v.feedTree(c) })
	}, 260, 600)
	if err := tt.Click(v.text("sidebar.batchDelete.cancel")); err != nil {
		t.Fatal(err)
	}
	if v.multiSelect || len(v.selectedFeeds) != 0 || tt.HasText("Delete (1)") {
		t.Fatal("cancel left batch selection active")
	}
}

func TestSidebarAddFeedMenuLoadsCategoriesAndClearsStaleError(t *testing.T) {
	v, _ := actionFixture(t)
	category, err := v.services.Business.Categories.AddCategory("Reading", 0)
	if err != nil {
		t.Fatal(err)
	}
	v.interactions.feedError = "Previous failure"
	v.interactions.feedCategory = 999
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { v.sidebarToolbar(c); v.feedTree(c) })
	}, 260, 600)
	if err := tt.Click(v.text("sidebar.addMenu")); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(v.text("sidebar.contextMenu.addFeed")); err != nil {
		t.Fatal(err)
	}
	if !v.interactions.addOpen || v.interactions.feedError != "" || v.interactions.feedCategory != 0 || len(v.interactions.feedCategories) != 1 || v.interactions.feedCategories[0].ID != category.ID {
		t.Fatal("sidebar add skipped shared dialog initialization")
	}
}
