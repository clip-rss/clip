package main

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) treeInlineName(c *ui.Context) {
	e := &v.treeEdit
	submit := func(restore bool) {
		if !e.open {
			return
		}
		e.restoreFocus = restore
		if strings.TrimSpace(e.name) == "" {
			e.open = false
			return
		}
		v.commitTreeEdit()
	}
	ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		input := ui.TextInput(c, &e.name).FillWidth().Height(22).Padding(0, 4).Radius(8).Border(1, c.Theme().Accent).Background(c.Theme().Background).Label(v.text("sidebar.contextMenu.rename")).OnChange(func() { e.failure = "" }).OnSubmit(func() { submit(true) })
		input.OnShortcut(0, ui.KeyEscape, func() { e.open = false; e.restoreFocus = true })
		if !e.inlineStarted {
			input.Focus().SetTextSelection(0, utf8.RuneCountInString(e.name))
			e.inlineStarted = true
		} else if e.open && !input.Focused() && e.failure == "" {
			submit(false)
		}
		if e.failure != "" {
			ui.Text(c, e.failure).Wrap().FontSize(12).TextColor(c.Theme().Danger).Role(ui.RoleAlert)
		}
	})
}
