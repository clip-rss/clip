package main

import (
	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

// shellInteractions owns durable control handles and modal state. Elements
// exist for one build only and must never be retained in application state.
type shellInteractions struct {
	search           ui.Handle
	searchSubmit     ui.Handle
	searchOpen       bool
	searchPanel      ui.Handle
	toolbarRest      ui.Handle
	historyPanel     ui.Handle
	historyItems     [5]ui.Handle
	historyOpen      bool
	historyDismissed bool
	historyError     string
	focusMode        bool
	settingsOpen     bool
	settingsError    string
	settingsTrigger  ui.Handle
	addTrigger       ui.Handle
	addOpen          bool
	feedURL          string
	feedURLInput     ui.Handle
	feedTitle        string
	feedCategory     int64
	feedCategories   []store.Category
	feedBusy         bool
	feedError        string
	preview          *api.FeedPreview
	filter           string
	oldestFirst      bool
	managementOpen   bool
}

func (v *runtimeView) routeShortcuts(c *ui.Context, refresh func()) {
	// The modal owns Escape, Enter and focus until it closes. Editing controls
	// retain every shortcut, including plain R, / and composed IME input.
	if v.interactions.searchOpen || v.interactions.historyOpen || v.interactions.settingsOpen || v.interactions.addOpen || v.treeEdit.open || v.typographyOpen || v.lightboxOpen || c.FocusTakesText() {
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyN) && !c.ShortcutRepeated() {
		v.openAddFeed()
	}
	if c.Shortcut(ui.Cmd, ui.KeyComma) && !c.ShortcutRepeated() {
		v.openSettings()
	}
	for _, binding := range []struct {
		key    ui.Key
		filter string
	}{{ui.Key1, "all"}, {ui.Key2, "unread"}, {ui.Key3, "starred"}} {
		if c.Shortcut(ui.Cmd, binding.key) {
			v.setFilter(binding.filter)
		}
	}
	if c.Shortcut(0, ui.KeySlash) && !v.interactions.focusMode {
		// The search field lives in a panel; opening it focuses the input on
		// the frame that builds it.
		v.interactions.searchOpen = true
	}
	if c.Shortcut(0, ui.KeyR) && !c.ShortcutRepeated() {
		refresh()
	}
	if c.Shortcut(ui.Shift, ui.KeyR) && !c.ShortcutRepeated() && v.forceRefresh != nil {
		v.forceRefresh()
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyF) && !c.ShortcutRepeated() {
		v.toggleFocus()
	}
	if v.interactions.focusMode && c.Shortcut(0, ui.KeyEscape) {
		v.toggleFocus()
	}
	if v.interactions.focusMode {
		if c.Shortcut(0, ui.KeyJ) || c.Shortcut(0, ui.KeyDown) {
			v.stepArticle(1)
		}
		if c.Shortcut(0, ui.KeyK) || c.Shortcut(0, ui.KeyUp) {
			v.stepArticle(-1)
		}
	}
	if c.Shortcut(0, ui.KeySpace) {
		v.readerScroll.Y += max(v.readerHeight-60, 100)
	}
	if c.Shortcut(ui.Shift, ui.KeySpace) {
		v.readerScroll.Y -= max(v.readerHeight-60, 100)
	}
	if c.Shortcut(0, ui.KeyPageDown) {
		v.readerScroll.Y += max(v.readerHeight-60, 100)
	}
	if c.Shortcut(0, ui.KeyPageUp) {
		v.readerScroll.Y -= max(v.readerHeight-60, 100)
	}
	if c.Shortcut(0, ui.KeyHome) {
		v.readerScroll.Y = 0
	}
	if c.Shortcut(0, ui.KeyEnd) {
		v.readerScroll.Y = v.readerScroll.MaxY
	}
}

func (v *runtimeView) setFilter(filter string) {
	v.interactions.filter = filter
	v.search()
}

func (v *runtimeView) toggleFocus() {
	if v.selected != nil || v.interactions.focusMode {
		v.interactions.focusMode = !v.interactions.focusMode
		v.interactions.searchOpen = false
		v.readerReflow = true
	}
}

func (v *runtimeView) stepArticle(direction int) {
	if v.selected == nil {
		return
	}
	items := v.sortedItems()
	for index, item := range items {
		if item.ID == v.selected.ID {
			next := index + direction
			if next >= 0 && next < len(items) {
				v.selectArticle(items[next].ID)
			}
			return
		}
	}
}

func (v *runtimeView) clearSearchHistory(c *ui.Context) {
	state := v.state
	state.SearchHistory = nil
	if err := v.services.SaveUIState(state); err != nil {
		v.status = err.Error()
		v.interactions.historyError = err.Error()
		return
	}
	v.state = state
	if v.status == v.interactions.historyError {
		v.status = ""
	}
	v.interactions.historyError = ""
	v.interactions.search.Focus(c)
	c.Toast(v.text("native.historyCleared"))
}
