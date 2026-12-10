package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// readerSearchToggle opens the search panel from the reader toolbar.
func (v *runtimeView) readerSearchToggle(c *ui.Context) ui.Element {
	state := &v.interactions
	button := readerToolbarButton(c.Key("reader-search"), magnifierIcon, state.searchOpen || v.query != "").
		Label(v.text("native.search")).Tooltip(v.text("native.search"))
	button.OnClick(func() {
		state.searchOpen = !state.searchOpen
		state.historyOpen = false
		// A fresh open shows recent searches again after an Escape dismissal.
		state.historyDismissed = false
	})
	return button
}

// searchPanelRadius rounds the search popup and everything inside it, so the
// field, history rows and header actions share the panel's corner radius.
const searchPanelRadius float32 = 8

// readerSearchPanel draws the search field and, while the query is empty,
// the recent searches. The input takes focus when the panel is born, so the
// slash shortcut opens it ready to type.
func (v *runtimeView) readerSearchPanel(c *ui.Context, anchor ui.Element) {
	state := &v.interactions
	width, _ := c.Size()
	shadow := ui.RGBA(0, 0, 0, 0.08)
	if c.Theme().Dark {
		shadow = ui.RGBA(0, 0, 0, 0.4)
	}
	panel := ui.PopoverBase(c.Key("reader-search-panel"), anchor, &state.searchOpen, func(panel ui.Element) {
		panel.Bind(&state.searchPanel).Width(min(360, width-32)).Margin(4, 0, 0).Padding(8).Radius(searchPanelRadius).
			Background(c.Theme().Background).Border(1, c.Theme().Border).
			Shadow(0, 2, 8, 0, shadow).Transition(shellFadeMotion())
		ui.Box(c.Key("search-field")).FillWidth().Height(32).Children(func() {
			input := ui.TextInput(c.Key("toolbar-search"), &v.query).FillWidth().Height(32).Padding(4, 32, 4, 32).Radius(searchPanelRadius).
				Background(c.Theme().Surface).TextColor(c.Theme().Text).
				Bind(&state.search).AutoFocus().
				Label(v.text("toolbar.search.placeholder")).Placeholder(v.text("toolbar.search.placeholder")).Tooltip(v.text("toolbar.search.placeholder")).
				OnSubmit(func() {
					// Keep the field open so a query can be adjusted and run
					// again; Escape or a press outside closes the panel.
					v.search()
				}).
				OnChange(func() {
					state.historyDismissed = false
					if v.requests != nil {
						v.requests.DebounceSearch(300*time.Millisecond, func() { v.loadItems(true) })
					}
				})
			if input.Hovered() {
				input.BorderColor(c.Theme().Accent)
			}
			input.OnShortcut(0, ui.KeyEscape, func() {
				state.historyOpen = false
				state.historyDismissed = true
				v.query = ""
				v.search()
				state.searchOpen = false
				state.toolbarRest.Focus(c)
			})
			input.OnShortcut(0, ui.KeyDown, func() {
				if state.historyOpen && len(state.historyItems) > 0 {
					state.historyItems[0].Focus(c)
				}
			})
			ui.Icon(c, magnifierIcon).Absolute().Left(8).Top(8).Width(16).Height(16).TextColor(c.Theme().TextMuted).AccessHidden(true)
			if v.query != "" {
				articleIconButton(c.Key("search-clear"), clearIcon).Width(24).Height(24).Padding(4).Absolute().Right(4).Top(4).
					Label(v.text("toolbar.clearSearch")).Tooltip(v.text("toolbar.clearSearch")).OnClick(func() {
					v.query = ""
					v.search()
					state.search.Focus(c)
				})
			}
		})
		state.historyOpen = strings.TrimSpace(v.query) == "" && len(v.state.SearchHistory) > 0 && !state.historyDismissed
		if state.historyOpen {
			v.searchHistoryList(c, state)
		}
	})
	if panel.Dismissed() {
		state.historyOpen = false
		if state.searchPanel.FocusWithin(c) {
			state.toolbarRest.Focus(c)
		}
	}
}

// searchHistoryList is the inline history below the search field. Terms keep
// the keyboard reach of the previous floating history panel.
func (v *runtimeView) searchHistoryList(c *ui.Context, state *shellInteractions) {
	ui.Box(c).FillWidth().Height(1).Margin(8, 0, 0).Background(c.Theme().Border)
	ui.Row(c).FillWidth().Padding(4, 8, 6).Gap(8).Children(func() {
		ui.Text(c, v.text("toolbar.searchHistory")).FontSize(12).Italic().TextColor(c.Theme().TextMuted).Grow(1).MinWidth(0).SingleLine()
		historyButton(c.Key("clear"), v.text("toolbar.clearSearchHistory")).FontSize(12).Italic().Padding(1, 6).KeepFocus().OnClick(func() { v.clearSearchHistory(c) })
	})
	if state.historyError != "" {
		ui.Text(c, state.historyError).Wrap().MaxLines(3).Tooltip(state.historyError).FontSize(12).TextColor(c.Theme().Danger).Role(ui.RoleAlert)
	}
	ui.Column(c).FillWidth().Children(func() {
		terms := v.state.SearchHistory
		for index, term := range terms {
			if index >= len(state.historyItems) {
				break
			}
			button := historyButton(c.Key("term-"+strconv.Itoa(index)), term).TextColor(c.Theme().Text).FillWidth().Height(32).Padding(6, 10).KeepFocus().Bind(&state.historyItems[index]).OnClick(func() {
				v.query = term
				state.historyOpen = false
				state.searchOpen = false
				state.toolbarRest.Focus(c)
				v.search()
			})
			button.OnShortcut(0, ui.KeyDown, func() { state.historyItems[min(index+1, min(len(terms), len(state.historyItems))-1)].Focus(c) })
			button.OnShortcut(0, ui.KeyUp, func() {
				if index == 0 {
					state.search.Focus(c)
				} else {
					state.historyItems[index-1].Focus(c)
				}
			})
		}
	})
}

func historyButton(c *ui.Context, label string) ui.Element {
	button := ui.ButtonBase(c).Radius(searchPanelRadius).Background(ui.Transparent).TextColor(c.Theme().TextMuted).
		Justify(ui.Start).Transition(shellColorMotion()).Label(label).Tooltip(label)
	if button.Hovered() {
		button.Background(c.Theme().SurfaceHover).TextColor(c.Theme().Text)
	}
	return button.Children(func() { ui.Text(c, label).SingleLine().Grow(1).MinWidth(0) })
}
