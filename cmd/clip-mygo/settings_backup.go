package main

import (
	"context"
	"fmt"
	"strconv"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/opmlbackup"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) settingsBackup(c *ui.Context) {
	s := &v.settingsPage
	ui.Text(c, v.text("settings.backup.webdav.title")).FontSize(18).Bold()
	items := make([]func(*ui.Context), 0, 6)
	for _, field := range []struct {
		key, description string
		value            *string
	}{{"url", "settings.backup.webdav.urlDesc", &s.webdav.URL}, {"username", "", &s.webdav.Username}, {"password", "settings.backup.webdav.passwordDesc", &s.webdav.Password}} {
		key := "settings.backup.webdav." + field.key
		items = append(items, func(c *ui.Context) {
			v.settingsItem(c, key, field.description, func(c *ui.Context) {
				input := ui.TextInput(c.Key("webdav-"+field.key), field.value).FillWidth().Label(v.text(key)).Disabled(s.busy)
				if field.key == "password" {
					input.Password()
					if s.hasPassword {
						input.Placeholder(v.text("settings.backup.webdav.passwordKeep"))
					}
				}
			})
		})
	}
	items = append(items,
		func(c *ui.Context) {
			v.settingsItem(c, "settings.backup.webdav.test", "", func(c *ui.Context) {
				v.settingsActionButton(c, "settings.backup.webdav.test", "settings.backup.webdav.test").Disabled(s.busy).OnClick(func() {
					cfg, service := s.webdav, v.services.Business.WebDAV
					v.settingsOperation("settings.backup.webdav.test", func(ctx context.Context) (feedbackMessage, error) {
						result, err := api.TestWebDAVConnectionContext(ctx, service, cfg)
						if err == nil && !result.OK {
							err = fmt.Errorf("%s %s", result.Message, result.Hint)
						}
						return feedbackMessage{key: "settings.backup.webdav.testSuccess"}, err
					}, nil)
				})
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.backup.webdav.save", "", func(c *ui.Context) {
				shellButton(c, v.text("settings.backup.webdav.save")).Disabled(s.busy).OnClick(func() {
					if err := v.services.Business.WebDAV.SaveWebDAVConfig(s.webdav); err != nil {
						v.setSettingsError(err.Error())
						return
					}
					cfg, err := v.services.Business.WebDAV.GetWebDAVConfig()
					if err != nil {
						v.setSettingsError(err.Error())
						return
					}
					s.webdav.Password, s.hasPassword = "", cfg.HasPassword
					s.backups = nil
					v.setSettingsMessage(feedbackMessage{key: "settings.backup.webdav.saved"})
				})
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.backup.webdav.clear", "settings.backup.webdav.clearDesc", func(c *ui.Context) {
				shellButton(c, v.text("settings.backup.webdav.clear")).Disabled(s.busy).OnClick(func() { s.confirmAction = "clear-webdav" })
			})
		},
	)
	settingsRows(c, items...)
	ui.Text(c, v.text("settings.backup.opml.title")).FontSize(18).Bold()
	last := v.text("settings.backup.opml.never")
	if !s.backupStatus.LastBackupAt.IsZero() {
		last = s.backupStatus.LastBackupAt.Local().Format("2006-01-02 15:04:05")
	}
	settingsRows(c,
		func(c *ui.Context) {
			v.settingsItem(c, "settings.backup.opml.retention", "settings.backup.opml.retentionDesc", func(c *ui.Context) {
				ui.Row(c).Width(100).Gap(8).AlignItems(ui.Center).Justify(ui.End).Children(func() {
					ui.Text(c, strconv.Itoa(int(s.retention))).Width(32).SingleLine()
					ui.Stepper(c.Key("retention"), &s.retention, 1, 100, 1).Label(v.text("settings.backup.opml.retention")).Disabled(s.busy)
				})
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.backup.opml.save", "", func(c *ui.Context) {
				shellButton(c, v.text("settings.backup.opml.save")).Disabled(s.busy).OnClick(func() {
					if err := v.services.Business.OPMLBackup.SaveOPMLBackupConfig(opmlbackup.Config{Retention: int(s.retention)}); err != nil {
						v.setSettingsError(err.Error())
						return
					}
					v.setSettingsMessage(feedbackMessage{key: "settings.backup.opml.saved"})
				})
			})
		},
		func(c *ui.Context) {
			ui.Text(c, v.text("settings.backup.opml.lastBackup")+": "+last).Wrap()
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.backup.opml.backupNow", "", func(c *ui.Context) {
				v.settingsActionButton(c, "settings.backup.opml.backupNow", "settings.backup.opml.backupNow").Disabled(s.busy || s.webdav.URL == "").OnClick(func() {
					service := v.services.Business.OPMLBackup
					v.settingsOperation("settings.backup.opml.backupNow", func(ctx context.Context) (feedbackMessage, error) {
						info, err := api.BackupOPMLToCloudContext(ctx, service)
						return feedbackMessage{key: "settings.backup.opml.backupSuccess", parameters: map[string]string{"size": fmt.Sprintf("%.1f", float64(info.Size)/1024)}}, err
					}, v.reloadBackupHistory)
				})
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.backup.opml.refresh", "", func(c *ui.Context) {
				v.settingsActionButton(c, "settings.backup.opml.refresh", "settings.backup.opml.refresh").Disabled(s.busy || s.webdav.URL == "").OnClick(v.reloadBackupHistory)
			})
		},
	)
	ui.Text(c, v.text("settings.backup.opml.history")).Bold()
	if len(s.backups) == 0 {
		ui.Text(c, v.text("settings.backup.opml.historyEmpty")).Wrap()
	}
	for _, backup := range s.backups {
		ui.Column(c.Key("backup/"+backup.ID)).FillWidth().Padding(12).Gap(8).Border(1, c.Theme().Border).Radius(8).Children(func() {
			ui.Text(c, backup.CreatedAt.Local().Format("2006-01-02 15:04:05")+" · "+backup.DeviceName).Wrap()
			ui.Text(c, fmt.Sprintf("%.1f KiB", float64(backup.Size)/1024))
			ui.Row(c).Gap(8).Children(func() {
				v.settingsActionButton(c, "settings.backup.opml.restore/"+backup.ID, "settings.backup.opml.restore").Label(v.text("settings.backup.opml.restore")).Disabled(s.busy || v.showSettingsMessage == nil).OnClick(func() { v.confirmCloudBackup(backup.ID, "restore") })
				v.settingsActionButton(c, "settings.backup.opml.delete/"+backup.ID, "settings.backup.opml.delete").Label(v.text("settings.backup.opml.delete")).Disabled(s.busy || v.showSettingsMessage == nil).OnClick(func() { v.confirmCloudBackup(backup.ID, "delete") })
			})
		})
	}
	switch s.confirmAction {
	case "clear-webdav":
		v.settingsConfirm(c, "settings.backup.webdav.clearDesc", func() {
			if err := v.services.Business.WebDAV.ClearWebDAVConfig(); err != nil {
				v.setSettingsError(err.Error())
				return
			}
			s.webdav, s.hasPassword, s.backups = api.WebDAVInput{}, false, nil
			v.setSettingsMessage(feedbackMessage{key: "settings.backup.webdav.cleared"})
		})
	}
}

func (v *runtimeView) confirmCloudBackup(id, action string) {
	if v.settingsPage.busy || v.showSettingsMessage == nil {
		return
	}
	key := "settings.backup.opml." + action
	options := mygo.MessageOptions{
		Title: v.text(key), Detail: id,
		Buttons:       []string{v.text("native.cancel"), v.text(key + "Confirm")},
		DefaultButton: 0, CancelButton: 0,
	}
	switch action {
	case "restore":
		options.Type, options.Message = mygo.MessageQuestion, v.text("native.confirmCloudRestore")
	case "delete":
		options.Type, options.Message = mygo.MessageWarning, v.text("native.confirmCloudDelete")
		options.DestructiveButtons = []int{1}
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
	service := v.services.Business.OPMLBackup
	switch action {
	case "restore":
		if err := v.flushNote(); err != nil {
			v.setSettingsError(err.Error())
			return
		}
		v.settingsOperation(key+"/"+id, func(ctx context.Context) (feedbackMessage, error) {
			result, err := api.RestoreOPMLFromCloudContext(ctx, service, id)
			return feedbackMessage{key: "settings.backup.opml.restoreSuccess", parameters: map[string]string{"feeds": strconv.Itoa(result.Feeds), "categories": strconv.Itoa(result.Categories), "skipped": strconv.Itoa(result.Skipped)}}, err
		}, v.reloadBusinessState)
	case "delete":
		v.settingsOperation(key+"/"+id, func(ctx context.Context) (feedbackMessage, error) {
			return feedbackMessage{key: "settings.backup.opml.deleteSuccess"}, api.DeleteOPMLBackupContext(ctx, service, id)
		}, v.reloadBackupHistory)
	}
}

func (v *runtimeView) reloadBackupHistory() {
	service := v.services.Business.OPMLBackup
	previous := v.settingsPage.feedback
	if previous.key != "settings.backup.opml.backupSuccess" && previous.key != "settings.backup.opml.deleteSuccess" {
		previous = feedbackMessage{}
	}
	var backups []opmlbackup.BackupInfo
	var status opmlbackup.Status
	v.settingsOperation("settings.backup.opml.refresh", func(ctx context.Context) (feedbackMessage, error) {
		var err error
		backups, err = api.ListOPMLBackupsContext(ctx, service)
		if err == nil {
			status, err = service.GetOPMLBackupStatus()
		}
		return previous, err
	}, func() { v.settingsPage.backups, v.settingsPage.backupStatus = backups, status })
}

func (v *runtimeView) settingsConfirm(c *ui.Context, key string, action func()) {
	ui.Column(c.Key("settings-confirm")).FillWidth().Padding(12).Gap(8).Border(1, c.Theme().Danger).Radius(8).Children(func() {
		ui.Text(c, v.text(key)).Wrap().Role(ui.RoleAlert)
		if v.settingsPage.confirmID != "" {
			ui.Text(c, v.settingsPage.confirmID).Wrap()
		}
		ui.Row(c).Gap(8).Children(func() {
			v.shellGlassButton(c, v.text("native.cancel")).OnClick(func() { v.settingsPage.confirmAction, v.settingsPage.confirmID = "", "" })
			v.shellGlassPrimaryButton(c, v.text("native.confirm")).Disabled(v.settingsPage.busy).OnClick(func() { v.settingsPage.confirmAction, v.settingsPage.confirmID = "", ""; action() })
		})
	})
}
