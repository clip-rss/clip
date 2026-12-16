package main

import (
	"image/color"
	"slices"
	"strconv"
	"testing"

	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestErroredFeedsStayInCategoryAndCleanupUsesContextMenu(t *testing.T) {
	v, _ := actionFixture(t)
	parent := int64(42)
	failure := "Fixture network failure"
	v.categories = []store.Category{{ID: parent, Name: "Parent"}}
	v.feeds[0].CategoryID = &parent
	v.feeds[0].ErrorCount, v.feeds[0].LastError = 1, &failure
	v.feeds = append(v.feeds, store.Feed{ID: 100, Title: "Uncategorized error", Status: "error"})
	tt := ui.NewTester(func(c *ui.Context) { v.feedTree(c) }, 500, 800)
	if _, ok := tt.Find("Feed"); !ok {
		t.Fatal("categorized error missing")
	}
	if _, ok := tt.Find("Uncategorized error"); !ok {
		t.Fatal("uncategorized error missing")
	}
	v.state.CollapsedCategories = map[int64]bool{parent: true}
	tt.Frame()
	if _, ok := tt.Find("Feed"); ok {
		t.Fatal("collapsed error escaped its category")
	}
	if _, ok := tt.Find("Uncategorized error"); !ok {
		t.Fatal("collapse hid unrelated error")
	}
	label := i18n.Text(v.settings.Language, "sidebar.contextMenu.deleteErrored", map[string]string{"count": strconv.Itoa(2)})
	if tt.HasText(label) {
		t.Fatal("error cleanup remains a permanent sidebar row")
	}
	if err := tt.RightClick("Uncategorized error"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(label); err != nil {
		t.Fatal(err)
	}
	if !v.treeEdit.open || v.treeEdit.kind != "deleteFeeds" || len(v.treeEdit.ids) != 2 {
		t.Fatalf("context cleanup lost hidden error feeds: %+v", v.treeEdit)
	}
}

func TestNativeCategoryScopeCollapseRenameAndCascadeDelete(t *testing.T) {
	v, next := actionFixture(t)
	parent, err := v.services.Business.Categories.AddCategory("Parent", 0)
	if err != nil {
		t.Fatal(err)
	}
	child, err := v.services.Business.Categories.AddCategory("Child", parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	v.moveFeed(v.feeds[0].ID, child.ID)
	next()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { v.feedTree(c) })
		v.treeEditorDialog(c)
	}, 500, 800)
	if !tt.HasText("Parent") || !tt.HasText("Child") || !tt.HasText("Feed") {
		t.Fatal("nested category tree missing")
	}
	if err := tt.Click("Parent"); err != nil {
		t.Fatal(err)
	}
	next()
	if v.categoryID != parent.ID || len(v.items) != 2 {
		t.Fatal("parent scope did not include descendant articles")
	}
	if err := tt.Click("Parent " + v.text("sidebar.chevron.collapse")); err != nil {
		t.Fatal(err)
	}
	_, childVisible := tt.AccessByRole(ui.RoleButton, "Child")
	_, feedVisible := tt.AccessByRole(ui.RoleButton, "Feed")
	if childVisible || feedVisible {
		t.Fatal("collapsed category still rendered descendants")
	}
	saved, err := v.services.LoadUIState()
	if err != nil || !saved.CollapsedCategories[parent.ID] {
		t.Fatal("collapse was not saved")
	}
	v.toggleCategory(parent.ID)
	tt.Frame()
	if err := tt.RightClick("Child"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(v.text("sidebar.contextMenu.rename")); err != nil {
		t.Fatal(err)
	}
	tt.Type("Renamed child")
	tt.Key(0, ui.KeyEnter)
	next()
	tt.Frame()
	if !tt.HasText("Renamed child") {
		t.Fatalf("rename did not persist: %s", v.treeEdit.failure)
	}
	if err := tt.RightClick("Parent"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(v.text("sidebar.contextMenu.delete")); err != nil {
		t.Fatal(err)
	}
	if !v.treeEdit.open {
		t.Fatal("delete skipped confirmation")
	}
	if err := tt.Click(v.text("native.confirm")); err != nil {
		t.Fatal(err)
	}
	next()
	tt.Frame()
	if len(v.categories) != 0 || v.feeds[0].CategoryID != nil || v.categoryID != 0 || !tt.HasText("Feed") {
		t.Fatal("category cascade did not preserve feeds as uncategorized")
	}
}

func TestCategoryWholeRowSelectionAndIndependentChevron(t *testing.T) {
	v, next := actionFixture(t)
	parent, err := v.services.Business.Categories.AddCategory("Parent", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.services.Business.Categories.AddCategory("Child", parent.ID); err != nil {
		t.Fatal(err)
	}
	v.reloadBusinessState()
	next()
	theme := shellTheme("light", false)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(&theme)
		ui.Column(c).Fill().Children(func() { v.feedTree(c) })
	}, 260, 600)
	if err := tt.Click("Parent " + v.text("sidebar.chevron.collapse")); err != nil {
		t.Fatal(err)
	}
	if v.categoryID != 0 || !v.state.CollapsedCategories[parent.ID] {
		t.Fatal("chevron changed selected scope")
	}
	row, ok := tt.AccessByRole(ui.RoleButton, "Parent")
	if !ok || row.Bounds.X != 0 || row.Bounds.W != 260 {
		t.Fatalf("category hit area is not the whole row: %+v", row)
	}
	all, ok := tt.AccessByRole(ui.RoleButton, v.text("sidebar.allArticles"))
	if !ok || row.Bounds.Y != all.Bounds.Y+all.Bounds.H {
		t.Fatal("category introduced an empty row after all articles")
	}
	// The left strip belongs to navigation, rather than just the title after the chevron.
	tt.Press(row.Bounds.X+1, row.Bounds.Y+12)
	tt.Release(row.Bounds.X+1, row.Bounds.Y+12)
	next()
	tt.Frame()
	if v.categoryID != parent.ID || !tt.Focused("Parent") {
		t.Fatal("row padding did not select and focus category")
	}
	r, g, b, _ := tt.Image().At(int(row.Bounds.X+1), int(row.Bounds.Y+12)).RGBA()
	if uint8(r>>8) != theme.Accent.R || uint8(g>>8) != theme.Accent.G || uint8(b>>8) != theme.Accent.B {
		t.Fatal("selection mark is not on the whole row's left edge")
	}
	tt.Key(0, ui.KeyRight)
	if v.state.CollapsedCategories[parent.ID] || !tt.HasText("Child") {
		t.Fatal("right arrow did not expand focused category")
	}
	tt.Key(0, ui.KeyLeft)
	if !v.state.CollapsedCategories[parent.ID] {
		t.Fatal("left arrow did not collapse focused category")
	}
	tt.Key(0, ui.KeyLeft)
	if !v.state.CollapsedCategories[parent.ID] {
		t.Fatal("repeated left arrow toggled instead of remaining collapsed")
	}
}

func TestNativeFeedDragMovePauseAndDeleteClearsReader(t *testing.T) {
	v, next := actionFixture(t)
	category, err := v.services.Business.Categories.AddCategory("Target", 0)
	if err != nil {
		t.Fatal(err)
	}
	v.reloadBusinessState()
	next()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { v.feedTree(c) })
		v.treeEditorDialog(c)
	}, 500, 800)
	source, ok := tt.Find("Feed")
	if !ok {
		t.Fatal("drag source missing")
	}
	target, ok := tt.Find("Target")
	if !ok {
		t.Fatal("drop target missing")
	}
	tt.Press(source.X+8, source.Y+8)
	tt.Move(source.X+30, source.Y+12)
	tt.Move(target.X+8, target.Y+8)
	tt.Release(target.X+8, target.Y+8)
	next()
	tt.Frame()
	if v.feeds[0].CategoryID == nil || *v.feeds[0].CategoryID != category.ID {
		t.Fatal("native drag did not move feed")
	}
	if err := tt.RightClick("Feed"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(v.text("sidebar.contextMenu.resume")); err != nil {
		t.Fatal(err)
	}
	next()
	tt.Frame()
	if v.feeds[0].Status != "active" {
		t.Fatal("resume action did not persist")
	}
	v.selectArticle(v.items[0].ID)
	next()
	if err := tt.RightClick("Feed"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(v.text("sidebar.contextMenu.delete")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.text("native.confirm")); err != nil {
		t.Fatal(err)
	}
	next()
	if v.selected != nil || len(v.items) != 0 || len(v.feeds) != 0 || v.totalUnread != 0 {
		t.Fatal("source deletion left reader/list/count state")
	}
}

func TestFeedRowHoverRevealsDragHandleAndPlatformCursor(t *testing.T) {
	v, next := actionFixture(t)
	v.reloadBusinessState()
	next()
	theme := shellTheme("light", false)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(&theme)
		ui.Column(c).Fill().Children(func() { v.feedTree(c) })
	}, 300, 600)
	row, ok := tt.AccessByRole(ui.RoleButton, "Feed")
	if !ok {
		t.Fatal("feed row missing")
	}
	// The leading slot, left of the favicon, stays blank until hover.
	slotColors := func() map[color.RGBA]bool {
		seen := map[color.RGBA]bool{}
		for y := int(row.Bounds.Y + 8); y < int(row.Bounds.Y+24); y++ {
			for x := int(row.Bounds.X + 8); x < int(row.Bounds.X+24); x++ {
				seen[tt.Image().RGBAAt(x, y)] = true
			}
		}
		return seen
	}
	tt.Move(4, 560)
	tt.Frame()
	if got := tt.Cursor(); got != ui.CursorDefault {
		t.Fatalf("feed row shows cursor %v before hover", got)
	}
	if got := slotColors(); len(got) != 1 {
		t.Fatalf("drag handle painted without hover (%d colors)", len(got))
	}
	// Hovering the row reveals the handle but keeps the arrow; only the
	// handle itself changes the pointer.
	tt.Move(row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2)
	tt.Frame()
	if got := tt.Cursor(); got != ui.CursorDefault {
		t.Fatalf("hovering the row shows cursor %v, want default", got)
	}
	if got := slotColors(); len(got) < 2 {
		t.Fatal("hover did not reveal the drag handle")
	}
	tt.Move(row.Bounds.X+16, row.Bounds.Y+16)
	tt.Frame()
	// Windows has no open-hand cursor (mygo maps CursorGrab to the link-like
	// Hand there), so it gets the move arrow; elsewhere the open hand. Pressing
	// the handle closes the hand (grabbing) on macOS/Linux, as when dragging.
	restore := feedDragCursorOS
	t.Cleanup(func() { feedDragCursorOS = restore })
	for _, tc := range []struct {
		os           string
		hover, press ui.Cursor
	}{
		{"windows", ui.CursorMove, ui.CursorMove},
		{"darwin", ui.CursorGrab, ui.CursorGrabbing},
		{"linux", ui.CursorGrab, ui.CursorGrabbing},
	} {
		feedDragCursorOS = tc.os
		tt.Frame()
		if got := tt.Cursor(); got != tc.hover {
			t.Fatalf("drag handle on %s shows cursor %v, want %v", tc.os, got, tc.hover)
		}
		tt.Press(row.Bounds.X+16, row.Bounds.Y+16)
		tt.Frame()
		if got := tt.Cursor(); got != tc.press {
			t.Fatalf("pressed drag handle on %s shows cursor %v, want %v", tc.os, got, tc.press)
		}
		tt.CancelPress()
		tt.Frame()
		if got := tt.Cursor(); got != tc.hover {
			t.Fatalf("released drag handle on %s shows cursor %v, want %v", tc.os, got, tc.hover)
		}
	}
}

func TestFeedTreeSortErrorScopeAndCycleDefense(t *testing.T) {
	failure := "failure"
	v := &runtimeView{settings: store.Settings{Language: "en"}, unread: map[int64]int{1: 2, 2: 1}, feeds: []store.Feed{{ID: 1, Title: "Zeta"}, {ID: 2, Title: "Alpha", ErrorCount: 1, LastError: &failure}}}
	if v.sortedFeeds()[0].ID != 2 {
		t.Fatal("default title sort incorrect")
	}
	v.state.FeedSort = "unreadDesc"
	if v.sortedFeeds()[0].ID != 1 {
		t.Fatal("unread sort incorrect")
	}
	v.categoryID = -1
	if allowed := v.scopeFeeds(); len(allowed) != 1 || !allowed[2] {
		t.Fatal("error group uses different failure semantics")
	}
	a, b := int64(1), int64(2)
	v.categories = []store.Category{{ID: a, ParentID: &b}, {ID: b, ParentID: &a}}
	if len(v.categoryDescendants(a)) != 2 {
		t.Fatal("category cycle traversal failed")
	}
}

func TestCategoryContextMenuRefreshesFolderFeeds(t *testing.T) {
	v, _ := actionFixture(t)
	parent, err := v.services.Business.Categories.AddCategory("Parent", 0)
	if err != nil {
		t.Fatal(err)
	}
	child, err := v.services.Business.Categories.AddCategory("Child", parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	v.moveFeed(v.feeds[0].ID, child.ID)
	extra := store.Feed{URL: "https://example.test/other", Title: "Other", Status: "paused", CategoryID: &parent.ID}
	if err := v.services.Store.CreateFeed(&extra); err != nil {
		t.Fatal(err)
	}
	v.reloadBusinessState()
	var refreshed []int64
	v.refreshFeeds = func(ids []int64) { refreshed = append([]int64(nil), ids...) }
	tt := ui.NewTester(func(c *ui.Context) { v.feedTree(c) }, 500, 800)
	if err := tt.RightClick("Parent"); err != nil {
		t.Fatal(err)
	}
	label := v.text("sidebar.contextMenu.refreshFolder")
	if !slices.Contains(tt.Menu(), label) {
		t.Fatalf("folder context menu missing refresh action: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(label); err != nil {
		t.Fatal(err)
	}
	if len(refreshed) != 2 || !slices.Contains(refreshed, v.feeds[0].ID) || !slices.Contains(refreshed, extra.ID) {
		t.Fatalf("folder refresh did not cover nested feeds: %v", refreshed)
	}
	if again := v.categoryFeedIDs(parent.ID); !slices.Contains(again, extra.ID) {
		t.Fatalf("category feed lookup lost direct feed: %v", again)
	}
}
