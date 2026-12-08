package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) sidebarFooter(c *ui.Context) {
	var latest time.Time
	for _, feed := range v.feeds {
		if feed.LastUpdated != nil && feed.LastUpdated.After(latest) {
			latest = *feed.LastUpdated
		}
	}
	ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
	ui.Row(c.Key("sidebar-footer")).FillWidth().Height(35).Padding(0, 8, 0, 16).Gap(2).Children(func() {
		ui.Text(c, v.text("sidebar.lastUpdated")+relativeTime(v.settings.Language, latest, time.Now())).FontSize(12).
			TextColor(c.Theme().TextMuted).SingleLine().MinWidth(0).Shrink(1)
		label := v.text("sidebar.refresh")
		if v.refreshing {
			label = v.text("sidebar.refreshing")
		}
		if v.refreshing {
			v.loadingIndicator(c).Width(15).Height(15).Label(label).Role(ui.RoleStatus)
		} else {
			articleIconButton(c.Key("sidebar-refresh"), refreshIcon).Width(24).Height(24).Padding(4).
				Label(label).Tooltip(label).Disabled(v.refreshCurrent == nil).OnClick(func() { v.refreshCurrent() })
		}
	})
}
