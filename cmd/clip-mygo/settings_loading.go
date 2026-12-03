package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// Keep pending-operation feedback inside the button that started the work.
func (v *runtimeView) settingsActionButton(c *ui.Context, action, labelKey string) ui.Element {
	loading := v.settingsPage.busy && v.settingsPage.action == action
	if action == "settings.data.import" {
		loading = loading || v.importing
	}
	button := shellButton(c, v.text(labelKey)).Label(v.text(action)).Busy(loading)
	if loading {
		button.Row().Gap(6).AlignItems(ui.Center).Children(func() {
			v.loadingIndicator(c).Size(14, 14).Shrink(0)
			if action == "settings.data.restoreBtn" && v.settingsPage.progressLabel != "" {
				ui.Text(c, fmt.Sprintf("%d%%", int(v.settingsPage.progress*100))).SingleLine()
			}
		})
	}
	return button
}
