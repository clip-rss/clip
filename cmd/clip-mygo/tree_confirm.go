package main

import (
	"strconv"

	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) treeConfirmDialog(c *ui.Context) {
	e := &v.treeEdit
	prefix, description := "sidebar.deleteFeed", "description"
	if e.kind == "deleteCategory" {
		prefix = "sidebar.deleteFolder"
	}
	if e.kind == "deleteFeeds" {
		description = "batchDescription"
	}
	if e.kind == "cleanFeed" {
		prefix = "sidebar.cleanFeed"
	}
	shellModalLayout(c.Key("tree-confirm"), &e.open, 24, func() {
		width, height := c.Size()
		ui.Column(c).Width(min(352, width-88)).Gap(8).Children(func() {
			ui.Text(c, v.text(prefix+".title")).FontSize(16).FontWeight(600)
			ui.Scroll(c).FillWidth().MaxHeight(max(100, height-180)).Children(func() {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					ui.Text(c, i18n.Text(v.settings.Language, prefix+"."+description, map[string]string{"title": e.name, "name": e.name, "count": strconv.Itoa(len(e.ids))})).Wrap().LineHeight(1.6).TextColor(c.Theme().TextMuted)
					if e.failure != "" {
						ui.Text(c, e.failure).Wrap().Role(ui.RoleAlert).TextColor(c.Theme().Danger)
					}
				})
			})
			ui.Row(c).FillWidth().Margin(12, 0, 0).Gap(12).Children(func() {
				ui.Box(c).Grow(1)
				v.shellGlassButton(c, v.text("native.cancel")).Height(36).Padding(0, 16).AutoFocus().OnClick(func() { e.open = false })
				confirm := v.shellGlassPrimaryButton(c, v.text(prefix+".confirm")).Label(v.text("native.confirm")).Height(36).Padding(0, 16).FontWeight(500).OnClick(v.commitTreeEdit)
				if e.kind != "cleanFeed" {
					confirm.Material(v.tintedButtonMaterial(c.Theme().Danger))
				}
			})
		})
	})
}
