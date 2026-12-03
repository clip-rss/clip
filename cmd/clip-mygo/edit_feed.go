package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) editFeedDialog(c *ui.Context) {
	e := &v.treeEdit
	shellModalLayout(c.Key("edit-feed-dialog"), &e.open, 0, func() {
		width, height := c.Size()
		ui.Column(c).Width(min(480, width-40)).Children(func() {
			ui.Row(c).FillWidth().Height(56).Padding(0, 24).Children(func() {
				ui.Text(c, v.text("feed.edit.title")).FontSize(18).Bold().Grow(1)
				articleIconButton(c, clearIcon).Label(v.text("native.cancel") + " · " + v.text("feed.edit.title")).Tooltip(v.text("native.cancel")).OnClick(func() { e.open = false })
			})
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
			ui.Scroll(c.Key("edit-feed-body")).FillWidth().MaxHeight(max(100, height-180)).Children(func() {
				ui.Column(c).FillWidth().Padding(20, 24).Gap(8).Children(func() {
					ui.Text(c, v.text("feed.edit.url")).TextColor(c.Theme().TextMuted)
					ui.TextInput(c.Key("edit-url"), &e.url).FillWidth().Height(40).Radius(8).Background(c.Theme().SurfaceHover).Label(v.text("feed.edit.url")).AutoFocus()
					ui.Text(c, v.text("feed.edit.label")).Margin(8, 0, 0).TextColor(c.Theme().TextMuted)
					ui.TextInput(c.Key("edit-name"), &e.name).FillWidth().Height(40).Radius(8).Background(c.Theme().SurfaceHover).Label(v.text("feed.edit.label")).OnSubmit(v.commitTreeEdit)
					ui.Text(c, v.text("feed.edit.folder")).Margin(8, 0, 0).TextColor(c.Theme().TextMuted)
					v.categorySelect(c, &e.categoryID, v.categories, false, "feed.edit.folder")
					e.invalidNumbers = false
					ui.Row(c).FillWidth().Margin(8, 0, 0).Gap(16).Children(func() {
						for _, field := range []struct {
							key   string
							value *float64
							max   float64
						}{{"feed.edit.interval", &e.interval, 525600}, {"feed.edit.maxItems", &e.maxItems, 1000000}} {
							ui.Column(c.Key(field.key)).Grow(1).MinWidth(0).Gap(8).Children(func() {
								ui.Text(c, v.text(field.key)).Wrap().TextColor(c.Theme().TextMuted)
								if !shellIntegerInput(c, field.value, int(field.max), v.text(field.key)) {
									e.invalidNumbers = true
								}
							})
						}
					})
					if e.failure != "" {
						ui.Text(c, e.failure).Wrap().Role(ui.RoleAlert).TextColor(c.Theme().Danger)
					}
				})
			})
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
			ui.Row(c).FillWidth().Height(64).Padding(0, 24).Gap(12).Children(func() {
				ui.Box(c).Grow(1)
				v.shellGlassButton(c, v.text("native.cancel")).Height(40).OnClick(func() { e.open = false })
				v.shellGlassPrimaryButton(c, v.text("feed.edit.save")).Label(v.text("native.confirm")).Height(40).Disabled(strings.TrimSpace(e.url) == "" || strings.TrimSpace(e.name) == "" || e.invalidNumbers).OnClick(v.commitTreeEdit)
			})
		})
	})
}
