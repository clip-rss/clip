package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) readerFocusNavigation(c *ui.Context) {
	index, total := -1, len(v.items)
	for i, item := range v.sortedItems() {
		if v.selected != nil && item.ID == v.selected.ID {
			index = i
			break
		}
	}
	ui.Row(c.Key("focus-navigation")).FillWidth().Height(40).Shrink(0).Padding(0, 16).Gap(12).AlignItems(ui.Center).
		BorderWidth(1, 0, 0).BorderColor(c.Theme().Border).Children(func() {
		articleIconButton(c, arrowUpIcon).Label(v.text("focus.prev")).Tooltip(v.text("focus.prev")).Disabled(index <= 0).OnClick(func() { v.stepArticle(-1) })
		progress := float32(0)
		if v.readerScroll.MaxY > 0 {
			progress = v.readerScroll.Y / v.readerScroll.MaxY
		}
		ui.Text(c, fmt.Sprintf("%d / %d · %.0f%%", max(index+1, 0), total, progress*100)).Grow(1).TextAlign(ui.Center).FontSize(12).TextColor(c.Theme().TextMuted).Role(ui.RoleStatus)
		articleIconButton(c, arrowDownIcon).Label(v.text("focus.next")).Tooltip(v.text("focus.next")).Disabled(index < 0 || index >= total-1).OnClick(func() { v.stepArticle(1) })
	})
}

func (v *runtimeView) toggleNote() {
	if v.noteOpen {
		if err := v.flushNote(); err != nil {
			return
		}
	}
	v.noteOpen = !v.noteOpen
}
