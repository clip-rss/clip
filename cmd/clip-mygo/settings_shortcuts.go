package main

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) settingsShortcuts(c *ui.Context) {
	for _, shortcut := range []struct{ keys, label string }{
		{"Ctrl+N", "addFeed"}, {"Ctrl+,", "openSettings"},
		{"R", "refreshSelected"}, {"Shift+R", "forceRefresh"},
		{"/", "focusSearch"}, {"J / ↓", "nextArticle"}, {"K / ↑", "prevArticle"},
		{"Space", "scrollDown"}, {"Shift+Space", "scrollUp"},
		{"Ctrl+Shift+F", "toggleFocus"}, {"Esc", "exitFocus"},
		{"Ctrl+1", "filterAll"}, {"Ctrl+2", "filterUnread"}, {"Ctrl+3", "filterStarred"},
	} {
		keys := shortcut.keys
		if runtime.GOOS == "darwin" {
			keys = strings.ReplaceAll(keys, "Ctrl", "⌘")
		}
		ui.Row(c.Key("shortcut/" + shortcut.label)).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Row(c.Key("keys")).Width(240).MinWidth(180).Shrink(1).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				for i, combination := range strings.Split(keys, " / ") {
					if i > 0 {
						ui.Text(c, "/").FontSize(12).TextColor(c.Theme().TextMuted)
					}
					shortcutKeycaps(c.Key(combination), combination)
				}
			})
			ui.Text(c, v.text("settings.shortcuts."+shortcut.label)).Grow(1).MinWidth(0).Wrap()
		})
	}
}

func shortcutKeycaps(c *ui.Context, combination string) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		for i, key := range strings.Split(combination, "+") {
			if i > 0 {
				ui.Text(c, "+").FontSize(12).TextColor(c.Theme().TextMuted)
			}
			ui.Row(c.Key(key)).MinWidth(28).Height(28).Padding(0, 8).AlignItems(ui.Center).Justify(ui.Center).
				Background(c.Theme().Surface).Border(1, c.Theme().Border).Radius(6).Children(func() {
				ui.Text(c, key).FontSize(12).FontWeight(500).SingleLine()
			})
		}
	})
}
