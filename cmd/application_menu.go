package main

import (
	"runtime"

	"github.com/egoist/mygo"
)

func nativeApplicationMenu(v *runtimeView, children *childWindows) *mygo.Menu {
	about := &mygo.MenuItem{ID: "clip-about", Label: v.text("settings.tabs.about"), Click: func(*mygo.MenuItem, *mygo.Window) { v.settingsPage.tab = "about"; children.showSettings() }}
	check := &mygo.MenuItem{ID: "clip-update", Label: v.text("settings.about.checkUpdate"), Click: func(*mygo.MenuItem, *mygo.Window) { v.services.Business.System.CheckForUpdates() }}
	var items []*mygo.MenuItem
	if runtime.GOOS == "darwin" {
		items = append(items, &mygo.MenuItem{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{about, check, mygo.Separator(), {Role: mygo.RoleServices}, mygo.Separator(), {Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide}, mygo.Separator(), {Role: mygo.RoleQuit}}})
	} else {
		items = append(items, &mygo.MenuItem{Role: mygo.RoleFileMenu})
	}
	items = append(items, &mygo.MenuItem{Role: mygo.RoleEditMenu}, &mygo.MenuItem{Role: mygo.RoleViewMenu}, &mygo.MenuItem{Role: mygo.RoleWindowMenu})
	if runtime.GOOS != "darwin" {
		items = append(items, &mygo.MenuItem{Label: v.text("native.menuHelp"), Submenu: []*mygo.MenuItem{about, check}})
	}
	return mygo.NewMenu(items)
}
