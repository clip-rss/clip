package main

import (
	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"runtime"
	"sort"
	"strconv"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type feedDrag struct{ ID int64 }

// feedDragCursorOS selects the drag-handle pointer. Windows has no open-hand
// cursor, and mygo maps CursorGrab to the link-like Hand there, so Windows
// uses the four-way move arrow; macOS keeps the open hand. Tests override it
// to cover both mappings on the host platform.
var feedDragCursorOS = runtime.GOOS

// feedDragCursor is the drag-handle pointer: the open hand, or the closed
// hand while the handle is pressed, as macOS's grab/grabbing pair. Windows
// keeps the move arrow either way, its CursorGrabbing being the same
// four-way cursor.
func feedDragCursor(pressed bool) ui.Cursor {
	if feedDragCursorOS == "windows" {
		return ui.CursorMove
	}
	if pressed {
		return ui.CursorGrabbing
	}
	return ui.CursorGrab
}

func feedErrored(feed store.Feed) bool {
	return feed.Status == "error" || feed.ErrorCount > 0 && feed.LastError != nil && *feed.LastError != ""
}

func (v *runtimeView) categoryDescendants(id int64) map[int64]bool {
	ids := map[int64]bool{id: true}
	for changed := true; changed; {
		changed = false
		for _, category := range v.categories {
			if category.ParentID != nil && ids[*category.ParentID] && !ids[category.ID] {
				ids[category.ID], changed = true, true
			}
		}
	}
	return ids
}

func (v *runtimeView) scopeFeeds() map[int64]bool {
	if v.categoryID == 0 {
		return nil
	}
	allowed := map[int64]bool{}
	ids := v.categoryDescendants(v.categoryID)
	for _, feed := range v.feeds {
		if v.categoryID == -1 && feedErrored(feed) || feed.CategoryID != nil && ids[*feed.CategoryID] {
			allowed[feed.ID] = true
		}
	}
	return allowed
}

// categoryFeedIDs lists the feeds inside a folder, including feeds in its
// nested descendant folders, in feed-list order.
func (v *runtimeView) categoryFeedIDs(id int64) []int64 {
	ids := v.categoryDescendants(id)
	var feedIDs []int64
	for _, feed := range v.feeds {
		if feed.CategoryID != nil && ids[*feed.CategoryID] {
			feedIDs = append(feedIDs, feed.ID)
		}
	}
	return feedIDs
}

func (v *runtimeView) selectScope(feedID, categoryID int64) {
	if err := v.flushNote(); err != nil {
		v.status = err.Error()
		return
	}
	v.clearArticle()
	v.feedID, v.categoryID, v.query = feedID, categoryID, ""
	v.search()
}

func (v *runtimeView) sortedFeeds() []store.Feed {
	feeds := append([]store.Feed(nil), v.feeds...)
	compare := collate.New(language.Make(v.settings.Language))
	sort.SliceStable(feeds, func(i, j int) bool {
		switch v.state.FeedSort {
		case "created":
			return feeds[i].CreatedAt.After(feeds[j].CreatedAt)
		case "unreadAsc":
			return v.unread[feeds[i].ID] < v.unread[feeds[j].ID]
		case "unreadDesc":
			return v.unread[feeds[i].ID] > v.unread[feeds[j].ID]
		default:
			return compare.CompareString(feeds[i].Title, feeds[j].Title) < 0
		}
	})
	return feeds
}

func (v *runtimeView) toggleCategory(id int64) {
	if v.state.CollapsedCategories == nil {
		v.state.CollapsedCategories = map[int64]bool{}
	}
	v.state.CollapsedCategories[id] = !v.state.CollapsedCategories[id]
	if v.services != nil {
		if err := v.services.SaveUIState(v.state); err != nil {
			v.status = err.Error()
		}
	}
}

func (v *runtimeView) feedTree(c *ui.Context) {
	allSelected := v.feedID == 0 && v.categoryID == 0
	treeNavigationButton(c.Key("all-feeds"), allSelected).Label(v.text("sidebar.allArticles")).OnClick(func() { v.selectScope(0, 0) }).Children(func() {
		treeSelectionMark(c, allSelected)
		ui.Box(c).Width(16).Height(16).Shrink(0)
		ui.Icon(c, inboxIcon).Width(16).Height(16).Shrink(0)
		ui.Text(c, v.text("sidebar.allArticles")).Grow(1).MinWidth(0).SingleLine()
		v.unreadBadge(c, v.totalUnread, 0)
	})
	categories := append([]store.Category(nil), v.categories...)
	compare := collate.New(language.Make(v.settings.Language))
	sort.SliceStable(categories, func(i, j int) bool {
		if categories[i].SortOrder != categories[j].SortOrder {
			return categories[i].SortOrder < categories[j].SortOrder
		}
		return compare.CompareString(categories[i].Name, categories[j].Name) < 0
	})
	valid := map[int64]bool{}
	for _, category := range categories {
		valid[category.ID] = true
	}
	feeds := v.sortedFeeds()
	visited := map[int64]bool{}
	var walk func(int64, int)
	walk = func(parent int64, depth int) {
		if v.treeEdit.open && v.treeEdit.kind == "new" && v.treeEdit.parent == parent {
			ui.Row(c.Key("new-category")).FillWidth().Padding(5, 8, 5, float32(depth*16+30)).Children(func() { v.treeInlineName(c) })
		}
		for _, category := range categories {
			parentID := int64(0)
			if category.ParentID != nil && valid[*category.ParentID] {
				parentID = *category.ParentID
			}
			if parentID != parent || visited[category.ID] {
				continue
			}
			visited[category.ID] = true
			count, cappedUnread, capacity := v.categoryUnread(category.ID)
			editing := v.treeEdit.open && v.treeEdit.kind == "category" && v.treeEdit.id == category.ID
			rowContext := c.Key("category-" + strconv.FormatInt(category.ID, 10))
			var row ui.Element
			if editing {
				row = ui.Row(rowContext).FillWidth().MinHeight(32).Padding(4, 8, 4, float32(depth*16+8)).Gap(6)
			} else {
				row = treeNavigationButton(rowContext, v.categoryID == category.ID).
					Padding(4, 8, 4, float32(depth*16+8)).Label(category.Name).Tooltip(category.Name).
					OnClick(func() { v.selectScope(0, category.ID) })
				row.OnShortcut(0, ui.KeyLeft, func() {
					if !v.state.CollapsedCategories[category.ID] {
						v.toggleCategory(category.ID)
					}
				})
				row.OnShortcut(0, ui.KeyRight, func() {
					if v.state.CollapsedCategories[category.ID] {
						v.toggleCategory(category.ID)
					}
				})
			}
			row.Children(func() {
				treeSelectionMark(c, !editing && v.categoryID == category.ID)
				verb := "expand"
				if !v.state.CollapsedCategories[category.ID] {
					verb = "collapse"
				}
				ui.ButtonBase(c.Key("expand")).Width(16).Height(16).Padding(0).Radius(shellButtonRadius).TextColor(c.Theme().TextMuted).Transition(shellColorMotion()).Label(category.Name + " " + v.text("sidebar.chevron."+verb)).OnClick(func() { v.toggleCategory(category.ID) }).Children(func() {
					icon := ui.Icon(c, chevronIcon).Width(12).Height(12)
					if !v.state.CollapsedCategories[category.ID] {
						icon.Rotate(90)
					}
				})
				ui.Icon(c, folderIcon).Width(16).Height(16).Shrink(0)
				if editing {
					v.treeInlineName(c)
					return
				}
				ui.Text(c, category.Name).SingleLine().Grow(1).MinWidth(0)
				v.unreadBadgeLoad(c, count, cappedUnread, capacity)
			})
			if !v.treeEdit.open && v.treeEdit.restoreFocus && v.treeEdit.kind == "category" && v.treeEdit.id == category.ID {
				row.Focus()
				v.treeEdit.restoreFocus = false
			}
			row.ContextMenu(func(m *ui.Menu) {
				if m.Item(v.text("sidebar.contextMenu.rename")).Chosen() {
					v.editTree("category", category.ID, 0)
				}
				if m.Item(v.text("sidebar.contextMenu.newFolder")).Chosen() {
					v.editTree("new", 0, category.ID)
				}
				if feedIDs := v.categoryFeedIDs(category.ID); m.Item(v.text("sidebar.contextMenu.refreshFolder")).
					Disabled(len(feedIDs) == 0 || v.refreshFeeds == nil || v.refreshing).Chosen() {
					v.refreshFeeds(feedIDs)
				}
				if m.Item(v.text("sidebar.contextMenu.delete")).Danger().Chosen() {
					v.editTree("deleteCategory", category.ID, 0)
				}
			})
			if _, over := ui.DragOver[feedDrag](row); over {
				row.Background(c.Theme().Accent.Alpha(0.15))
			}
			if dragged, ok := ui.Drop[feedDrag](row); ok {
				v.moveFeed(dragged.ID, category.ID)
			}
			if !v.state.CollapsedCategories[category.ID] {
				walk(category.ID, depth+1)
				for _, feed := range feeds {
					if feed.CategoryID != nil && *feed.CategoryID == category.ID {
						v.feedRow(c, feed, depth+1)
					}
				}
			}
		}
	}
	walk(0, 0)
	uncategorized := ui.Column(c.Key("uncategorized-feeds")).FillWidth().MinHeight(8).Children(func() {
		for _, feed := range feeds {
			if feed.CategoryID == nil || !valid[*feed.CategoryID] {
				v.feedRow(c, feed, 0)
			}
		}
	})
	if _, over := ui.DragOver[feedDrag](uncategorized); over {
		uncategorized.Background(c.Theme().Accent.Alpha(0.15)).Radius(4)
	}
	if dragged, ok := ui.Drop[feedDrag](uncategorized); ok {
		v.moveFeed(dragged.ID, 0)
	}
}

func (v *runtimeView) feedRow(c *ui.Context, feed store.Feed, depth int) {
	ui.Row(c.Key("feed-"+strconv.FormatInt(feed.ID, 10))).FillWidth().Padding(0, 0, 0, float32(depth*16)).Children(func() {
		if v.treeEdit.open && v.treeEdit.kind == "feed" && v.treeEdit.id == feed.ID {
			ui.Row(c).FillWidth().Padding(5, 8, 5, 30).Gap(6).Children(func() { ui.Icon(c, globeIcon).Width(16).Height(16); v.treeInlineName(c) })
			return
		}
		if v.multiSelect {
			checked := v.selectedFeeds[feed.ID]
			ui.Checkbox(c, &checked, "").Label(v.text("sidebar.toggleMultiSelect") + " " + feed.Title).OnChange(func() {
				if v.selectedFeeds == nil {
					v.selectedFeeds = map[int64]bool{}
				}
				if checked {
					v.selectedFeeds[feed.ID] = true
				} else {
					delete(v.selectedFeeds, feed.ID)
				}
			})
		}
		button := treeNavigationButton(c.Key("feed-title"), v.feedID == feed.ID).Grow(1).MinWidth(0).Label(feed.Title).Tooltip(feed.Title).Drag(feedDrag{feed.ID}).OnClick(func() { v.selectScope(feed.ID, 0) })
		button.Children(func() {
			treeSelectionMark(c, v.feedID == feed.ID)
			// The leading slot keeps feed icons aligned with folder rows; on
			// hover it also shows the drag handle without shifting the row.
			// Only the handle itself takes the grab cursor, closed while the
			// handle is pressed.
			slot := ui.Row(c.Key("feed-drag-handle")).Width(16).Height(16).Shrink(0).Justify(ui.Center).AlignItems(ui.Center)
			if button.Hovered() {
				slot.Cursor(feedDragCursor(button.Pressed())).Children(func() {
					ui.Icon(c, dragHandleIcon).Width(15).Height(15).TextColor(c.Theme().TextMuted)
				})
			}
			var image ui.ImageSource
			if v.favicons != nil {
				image = v.favicons.get(feed.Icon)
			}
			if image != nil {
				ui.Image(c, image).Width(16).Height(16)
			} else {
				ui.Icon(c, globeIcon).Width(16).Height(16)
			}
			ui.Text(c, feed.Title).SingleLine().Grow(1).MinWidth(0)
			if v.refreshingFeeds[feed.ID] {
				v.loadingIndicator(c).Width(12).Height(12).Shrink(0).Label(v.text("sidebar.refreshing")).Role(ui.RoleStatus)
			}
			if feed.Status == "paused" {
				ui.Icon(c, pauseIcon).Width(12).Height(12).Shrink(0).TextColor(c.Theme().TextMuted.Alpha(0.7)).
					Label(v.text("sidebar.contextMenu.resume")).Tooltip(v.text("sidebar.contextMenu.resume"))
			}
			if feedErrored(feed) {
				message := v.text("sidebar.feedError")
				if feed.LastError != nil && *feed.LastError != "" {
					message = *feed.LastError
				}
				ui.Icon(c, warningIcon).Width(12).Height(12).Shrink(0).TextColor(c.Theme().Danger).Label(message).Tooltip(message)
			}
			v.unreadBadge(c, v.unread[feed.ID], feed.MaxItems)
		})
		if !v.treeEdit.open && v.treeEdit.restoreFocus && v.treeEdit.kind == "feed" && v.treeEdit.id == feed.ID {
			button.Focus()
			v.treeEdit.restoreFocus = false
		}
		button.ContextMenu(func(m *ui.Menu) {
			if m.Item(v.text("sidebar.contextMenu.rename")).Chosen() {
				v.editTree("feed", feed.ID, 0)
			}
			if m.Item(v.text("sidebar.contextMenu.edit")).Chosen() {
				v.editTree("editFeed", feed.ID, 0)
			}
			if m.Item(v.text("sidebar.contextMenu.refresh")).Disabled(v.refreshOne == nil || v.refreshing).Chosen() {
				v.refreshOne(feed.ID)
			}
			if m.Item(v.text("sidebar.contextMenu.cleanRead")).Chosen() {
				v.editTree("cleanFeed", feed.ID, 0)
			}
			pause := "pause"
			if feed.Status == "paused" {
				pause = "resume"
			}
			if m.Item(v.text("sidebar.contextMenu." + pause)).Chosen() {
				v.pauseFeed(feed.ID, feed.Status != "paused")
			}
			m.Submenu(v.text("feed.edit.folder"), func(m *ui.Menu) {
				if m.Item(v.text("native.uncategorized")).Chosen() {
					v.moveFeed(feed.ID, 0)
				}
				for _, category := range v.categories {
					if m.Item(category.Name).Chosen() {
						v.moveFeed(feed.ID, category.ID)
					}
				}
			})
			m.Separator()
			if m.Item(v.text("sidebar.contextMenu.info")).Chosen() {
				v.editTree("info", feed.ID, 0)
			}
			m.Separator()
			if m.Item(v.text("sidebar.contextMenu.delete")).Danger().Chosen() {
				v.editTree("deleteFeed", feed.ID, 0)
			}
			// Batch delete needs at least two feeds to make sense; with a
			// single feed the menu only offers the regular delete action.
			if len(v.feeds) > 1 && m.Item(v.text("sidebar.contextMenu.deleteBatch")).Danger().Chosen() {
				v.multiSelect = true
			}
			if count := v.errorFeedCount(); count > 0 {
				label := i18n.Text(v.settings.Language, "sidebar.contextMenu.deleteErrored", map[string]string{"count": strconv.Itoa(count)})
				if m.Item(label).Danger().Chosen() {
					v.confirmFeedBatch(true)
				}
			}
		})
	})
}

func treeNavigationButton(c *ui.Context, selected bool) ui.Element {
	button := ui.ButtonBase(c).FillWidth().Height(32).Padding(4, 8).Gap(6).Radius(shellButtonRadius).
		Justify(ui.Start).TextColor(c.Theme().Text).Background(ui.Transparent).Transition(shellColorMotion()).Selected(selected)
	if selected {
		opacity := float32(0.1)
		if button.Hovered() {
			opacity = 0.14
		}
		button.Background(c.Theme().Background.Mix(c.Theme().Accent, opacity)).TextColor(c.Theme().Accent).Bold()
	} else if button.Hovered() {
		button.Background(c.Theme().Accent.Alpha(0.1))
	}
	return button
}

func treeSelectionMark(c *ui.Context, selected bool) {
	if selected {
		ui.Box(c.Key("selection-mark")).Absolute().Left(0).Top(6).Width(3).Height(20).Radius(2).Background(c.Theme().Accent)
	}
}

func (v *runtimeView) unreadBadge(c *ui.Context, count, maxItems int) {
	v.unreadBadgeLoad(c, count, count, maxItems)
}

// Uncapped subscriptions still contribute to the displayed unread count, but
// cannot contribute to a retention load without a corresponding capacity.
func (v *runtimeView) categoryUnread(id int64) (total, capped, capacity int) {
	ids := v.categoryDescendants(id)
	for _, feed := range v.feeds {
		if feed.CategoryID == nil || !ids[*feed.CategoryID] {
			continue
		}
		count := v.unread[feed.ID]
		total += count
		if feed.MaxItems > 0 {
			capped += count
			capacity += feed.MaxItems
		}
	}
	return
}

func (v *runtimeView) unreadBadgeLoad(c *ui.Context, count, cappedUnread, capacity int) {
	if count <= 0 {
		return
	}
	color := c.Theme().Accent
	label := strconv.Itoa(count)
	if count > 999 {
		label = "999+"
	}
	tooltip := strconv.Itoa(count)
	if unreadNearLimit(cappedUnread, capacity) {
		label = "! " + label
		tooltip += " · " + v.text("sidebar.unreadNearLimit")
	}
	ui.Text(c, label).Tooltip(tooltip).FontSize(12).Shrink(0).MinWidth(20).
		Padding(1, 5).Radius(9).Background(color.Alpha(0.1)).TextColor(color)
}

// unreadNearLimit reports whether the unread load has reached 80% of the
// retention capacity. The badge keeps its accent color and prefixes an
// exclamation mark with an explanatory tooltip instead of changing color.
func unreadNearLimit(count, maxItems int) bool {
	if maxItems <= 0 {
		return false
	}
	return float32(count)/float32(maxItems) >= 0.8
}

func (v *runtimeView) errorFeedCount() int {
	count := 0
	for _, feed := range v.feeds {
		if feedErrored(feed) {
			count++
		}
	}
	return count
}

func (v *runtimeView) confirmFeedBatch(errored bool) {
	ids := []int64{}
	for _, feed := range v.feeds {
		if errored && feedErrored(feed) || !errored && v.selectedFeeds[feed.ID] {
			ids = append(ids, feed.ID)
		}
	}
	if len(ids) > 0 {
		v.treeEdit = treeEditor{open: true, kind: "deleteFeeds", ids: ids}
	}
}
