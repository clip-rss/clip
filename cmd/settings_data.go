package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) settingsData(c *ui.Context) {
	s := &v.settingsPage
	settingsRows(c,
		func(c *ui.Context) {
			v.settingsItem(c, "settings.data.dbPath", "settings.data.dbPathDesc", func(c *ui.Context) {
				path := v.services.Business.Settings.DatabasePath()
				ui.Text(c, path).FillWidth().SingleLine().Tooltip(path).Selectable()
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.data.clearCache", "settings.data.clearCacheDesc", func(c *ui.Context) {
				ui.Text(c, fmt.Sprintf("%.1f MiB", float64(s.cache.EstimatedBytes)/(1024*1024))).SingleLine()
				v.settingsActionButtonTone(c, "settings.data.clearCacheBtn", "settings.data.clearCacheBtn", settingsToneDanger).Disabled(s.busy || s.cache.CacheCount == 0 || v.showSettingsMessage == nil).OnClick(func() { v.confirmDataAction("clear-cache") })
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.data.opml", "settings.data.opmlDesc", func(c *ui.Context) {
				importButton := ui.MenuButton(c.Key("opml-import"), v.text("settings.data.import"), func(m *ui.Menu) {
					if m.Item(v.text("settings.data.importLocal")).Disabled(v.importSource == nil).Chosen() {
						v.importOPML()
					}
					if m.Item(v.text("native.remoteOPML")).Chosen() {
						v.openRemoteOPML()
					}
				}).Radius(shellButtonRadius).Label(v.text("settings.data.import")).Disabled(v.importing || s.busy).Busy(v.importing)
				if v.settingsGlass(c) {
					importButton = v.styleSettingsGlassControl(c, importButton)
				}
				if v.importing {
					importButton.Row().Gap(6).AlignItems(ui.Center).Children(func() {
						v.loadingIndicator(c).Size(14, 14).Shrink(0)
					})
				}
				v.settingsActionButton(c, "settings.data.export", "settings.data.export").Disabled(s.busy).OnClick(func() {
					service := v.services.Business.OPML
					v.settingsOperation("settings.data.export", func(context.Context) (feedbackMessage, error) {
						saved, err := service.ExportOPML()
						if !saved {
							return feedbackMessage{}, err
						}
						return feedbackMessage{key: "native.settingsExported"}, err
					}, nil)
				})
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.data.backup", "settings.data.backupDesc", func(c *ui.Context) {
				v.settingsActionButton(c, "settings.data.backupBtn", "settings.data.backupBtn").Disabled(s.busy).OnClick(func() {
					service := v.services.Business.Settings
					v.settingsOperation("settings.data.backupBtn", func(context.Context) (feedbackMessage, error) {
						saved, err := service.BackupDatabase()
						if !saved {
							return feedbackMessage{}, err
						}
						return feedbackMessage{key: "native.settingsExported"}, err
					}, nil)
				})
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.data.restore", "settings.data.restoreDesc", func(c *ui.Context) {
				v.settingsActionButtonTone(c, "settings.data.restoreBtn", "settings.data.restoreBtn", settingsToneDanger).Disabled(s.busy || v.showSettingsMessage == nil).OnClick(func() { v.confirmDataAction("restore-db") })
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.log.title", "settings.log.desc", func(c *ui.Context) {
				v.settingsButton(c, v.text("settings.log.openDir")).OnClick(func() {
					if err := v.services.Business.System.OpenLogDir(); err != nil {
						v.setSettingsError(err.Error())
					}
				})
			})
		},
	)
}

func (v *runtimeView) confirmDataAction(action string) {
	s := &v.settingsPage
	if s.busy || v.showSettingsMessage == nil {
		return
	}
	options := mygo.MessageOptions{
		Type:          mygo.MessageWarning,
		DefaultButton: 0, CancelButton: 0,
		DestructiveButtons: []int{1},
	}
	switch action {
	case "clear-cache":
		if s.cache.CacheCount == 0 {
			return
		}
		options.Title, options.Message = v.text("settings.data.clearCache"), v.text("settings.data.clearCacheDesc")
		options.Buttons = []string{v.text("native.cancel"), v.text("settings.data.clearCacheConfirm")}
	case "restore-db":
		options.Title, options.Message = v.text("settings.data.restore"), v.text("native.confirmDatabaseRestore")
		options.Buttons = []string{v.text("native.cancel"), v.text("settings.data.restoreBtn")}
	default:
		return
	}
	result, err := v.showSettingsMessage(options)
	if err != nil {
		v.setSettingsError(err.Error())
		return
	}
	if result.Button != 1 {
		return
	}
	service := v.services.Business.Settings
	switch action {
	case "clear-cache":
		if err := v.flushNote(); err != nil {
			v.setSettingsError(err.Error())
			return
		}
		var stats store.CacheStats
		v.settingsOperation("settings.data.clearCacheBtn", func(context.Context) (feedbackMessage, error) {
			count, err := service.ClearCache()
			if err == nil {
				stats, err = service.GetCacheStats()
			}
			return feedbackMessage{key: "native.cacheCleared", parameters: map[string]string{"count": strconv.FormatInt(count, 10)}}, err
		}, func() { s.cache = stats; v.reloadBusinessState() })
	case "restore-db":
		v.settingsOperation("settings.data.restoreBtn", func(context.Context) (feedbackMessage, error) {
			staged, err := service.RestoreDatabase()
			if !staged {
				return feedbackMessage{}, err
			}
			return feedbackMessage{key: "native.restoreRestart"}, err
		}, nil)
	}
}
