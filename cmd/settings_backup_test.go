package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/opmlbackup"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestWebDAVActionsShareOneRowAndClearUsesNativeDialog(t *testing.T) {
	for _, test := range []struct {
		name   string
		button int
		err    error
	}{
		{name: "cancel", button: 0},
		{name: "dismiss", button: -1},
		{name: "confirm", button: 1},
		{name: "dialog-error", button: 1, err: errors.New("message dialog unavailable")},
	} {
		t.Run(test.name, func(t *testing.T) {
			v, _ := actionFixture(t)
			v.settings.Language, v.settingsPage.tab = "zh", "backup"
			seeded := api.WebDAVInput{URL: "https://dav.example.test/", Username: "user", Password: "secret"}
			if err := v.services.Business.WebDAV.SaveWebDAVConfig(seeded); err != nil {
				t.Fatal(err)
			}
			v.initializeSettingsPage()
			v.settingsPage.backups = []opmlbackup.BackupInfo{{ID: "remote-1", DeviceName: "device"}}
			calls := 0
			v.showSettingsMessage = func(options mygo.MessageOptions) (mygo.MessageResult, error) {
				calls++
				if options.Title != v.text("settings.backup.webdav.clear") || options.Message != v.text("settings.backup.webdav.clearDesc") || options.Type != mygo.MessageWarning {
					t.Fatalf("dialog does not describe the clear action: %+v", options)
				}
				if !slices.Equal(options.Buttons, []string{v.text("native.cancel"), v.text("settings.backup.webdav.clearConfirm")}) || options.DefaultButton != 0 || options.CancelButton != 0 || !slices.Equal(options.DestructiveButtons, []int{1}) {
					t.Fatalf("dialog confirmation or cancellation buttons are incorrect: %+v", options)
				}
				if cfg, err := v.services.Business.WebDAV.GetWebDAVConfig(); err != nil || cfg.URL != seeded.URL || !cfg.HasPassword || v.settingsPage.busy {
					t.Fatal("configuration changed before dialog confirmation")
				}
				return mygo.MessageResult{Button: test.button}, test.err
			}
			tt := ui.NewTester(v.nativeSettingsFields, 900, 1000)
			keys := []string{"settings.backup.webdav.test", "settings.backup.webdav.save", "settings.backup.webdav.clear"}
			buttons := make([]ui.AccessInfo, len(keys))
			for i, key := range keys {
				info, ok := tt.AccessByRole(ui.RoleButton, v.text(key))
				if !ok || info.Disabled {
					t.Fatalf("%s button missing or disabled", key)
				}
				buttons[i] = info
			}
			baseY := buttons[0].Bounds.Y + buttons[0].Bounds.H/2
			for i := 1; i < len(buttons); i++ {
				b := buttons[i].Bounds
				cy := b.Y + b.H/2
				if diff := cy - baseY; diff > 1 || diff < -1 || b.X <= buttons[i-1].Bounds.X {
					t.Fatalf("WebDAV actions are not one left-to-right row: %+v", buttons)
				}
			}
			if tt.HasText(v.text("settings.backup.webdav.clearDesc")) {
				t.Fatal("clear description is still shown outside the dialog")
			}
			clearBounds := buttons[len(buttons)-1].Bounds
			tt.ClickAt(clearBounds.X+clearBounds.W/2, clearBounds.Y+clearBounds.H/2)
			tt.Frame()
			if calls != 1 {
				t.Fatal("clear action did not use a native message dialog")
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, v.text("native.confirm")); ok {
				t.Fatal("clear action still rendered an inline confirmation")
			}
			if test.err != nil {
				if cfg, err := v.services.Business.WebDAV.GetWebDAVConfig(); err != nil || cfg.URL != seeded.URL || !cfg.HasPassword || v.settingsPage.webdav.URL != seeded.URL || v.settingsPage.error != test.err.Error() || v.settingsPage.feedback.key != "" || len(v.settingsPage.backups) != 1 {
					t.Fatal("dialog error changed the configuration or state")
				}
				if _, ok := tt.AccessByRole(ui.RoleAlert, test.err.Error()); !ok {
					t.Fatal("dialog error did not produce a toast")
				}
				return
			}
			if test.button != 1 {
				if cfg, err := v.services.Business.WebDAV.GetWebDAVConfig(); err != nil || cfg.URL != seeded.URL || !cfg.HasPassword || v.settingsPage.webdav.URL != seeded.URL || !v.settingsPage.hasPassword || len(v.settingsPage.backups) != 1 || v.settingsPage.busy || v.settingsPage.error != "" || v.settingsPage.feedback.key != "" {
					t.Fatal("canceling the dialog changed the configuration or produced feedback")
				}
				return
			}
			cfg, err := v.services.Business.WebDAV.GetWebDAVConfig()
			if err != nil || cfg.URL != "" || cfg.Username != "" || cfg.HasPassword {
				t.Fatal("confirmation did not clear the stored configuration")
			}
			if v.settingsPage.webdav.URL != "" || v.settingsPage.webdav.Username != "" || v.settingsPage.hasPassword || v.settingsPage.backups != nil || v.settingsPage.feedback.key != "settings.backup.webdav.cleared" || v.settingsPage.busy {
				t.Fatal("confirmation did not reset the displayed WebDAV state")
			}
			if _, ok := tt.AccessByRole(ui.RoleStatus, v.text("settings.backup.webdav.cleared")); !ok {
				t.Fatal("cleared configuration did not show a result toast")
			}
		})
	}
}

func TestBackupSectionsHaveGap(t *testing.T) {
	v, _ := actionFixture(t)
	v.settings.Language, v.settingsPage.tab = "zh", "backup"
	tt := ui.NewTester(v.nativeSettingsFields, 900, 1200)
	opmlTitle, ok := tt.AccessByRole(ui.RoleText, v.text("settings.backup.opml.title"))
	if !ok {
		t.Fatal("cloud backup section title missing")
	}
	bottom := float32(0)
	for _, key := range []string{"settings.backup.webdav.test", "settings.backup.webdav.save", "settings.backup.webdav.clear"} {
		button, ok := tt.AccessByRole(ui.RoleButton, v.text(key))
		if !ok {
			t.Fatalf("%s button missing", key)
		}
		bottom = max(bottom, button.Bounds.Y+button.Bounds.H)
	}
	if gap := opmlTitle.Bounds.Y - bottom; gap < 24 {
		t.Fatalf("cloud backup section sits %.1f DIP below the WebDAV block, want at least 24", gap)
	}
}

func TestCloudBackupActionsUseMessageDialogBeforeStarting(t *testing.T) {
	for _, action := range []string{"restore", "delete"} {
		for _, test := range []struct {
			name   string
			button int
			err    error
		}{
			{name: "cancel", button: 0},
			{name: "dismiss", button: -1},
			{name: "confirm", button: 1},
			{name: "dialog-error", button: 1, err: errors.New("message dialog unavailable")},
		} {
			t.Run(action+"/"+test.name, func(t *testing.T) {
				v, next := actionFixture(t)
				v.settings.Language, v.settingsPage.tab = "zh", "backup"
				selectedID := "clip-feeds-20261123T120000-selected.opml"
				v.settingsPage.backups = []opmlbackup.BackupInfo{
					{ID: "clip-feeds-20261122T120000-first.opml", DeviceName: "first"},
					{ID: selectedID, DeviceName: "selected"},
				}
				calls := 0
				v.showSettingsMessage = func(options mygo.MessageOptions) (mygo.MessageResult, error) {
					calls++
					key := "settings.backup.opml." + action
					messageKey, messageType := "native.confirmCloudRestore", mygo.MessageQuestion
					var destructive []int
					if action == "delete" {
						messageKey, messageType = "native.confirmCloudDelete", mygo.MessageWarning
						destructive = []int{1}
					}
					if options.Title != v.text(key) || options.Message != v.text(messageKey) || options.Detail != selectedID || options.Type != messageType {
						t.Fatalf("dialog did not describe the selected backup action: %+v", options)
					}
					if !slices.Equal(options.Buttons, []string{v.text("native.cancel"), v.text(key + "Confirm")}) || options.DefaultButton != 0 || options.CancelButton != 0 || !slices.Equal(options.DestructiveButtons, destructive) {
						t.Fatalf("dialog cancellation or confirmation buttons are incorrect: %+v", options)
					}
					if v.settingsPage.busy {
						t.Fatal("backup operation started before dialog confirmation")
					}
					return mygo.MessageResult{Button: test.button}, test.err
				}
				tt := ui.NewTester(v.nativeSettingsFields, 900, 1600)
				// Select the second row to guard against callbacks using another backup's ID.
				var buttons []ui.AccessInfo
				for _, button := range tt.AccessAll() {
					if button.Role == ui.RoleButton && button.Name == v.text("settings.backup.opml."+action) {
						buttons = append(buttons, button)
					}
				}
				if len(buttons) != 2 || buttons[1].Disabled {
					t.Fatal("backup list action buttons missing or disabled")
				}
				bounds := buttons[1].Bounds
				tt.ClickAt(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
				tt.Frame()
				if calls != 1 || tt.HasText(v.text("native.confirmCloudRestore")) || tt.HasText(v.text("native.confirmCloudDelete")) {
					t.Fatal("backup action did not use a message dialog exclusively")
				}
				if test.err != nil {
					if v.settingsPage.busy || v.settingsPage.action != "" {
						t.Fatal("dialog error started a backup operation")
					}
					if _, ok := tt.AccessByRole(ui.RoleAlert, test.err.Error()); !ok {
						t.Fatal("dialog error did not produce a toast")
					}
					return
				}
				if test.button != 1 {
					if v.settingsPage.busy || v.settingsPage.action != "" || v.settingsPage.error != "" || v.settingsPage.feedback.key != "" {
						t.Fatal("canceling the dialog changed operation or feedback state")
					}
					return
				}
				if !v.settingsPage.busy || v.settingsPage.action != "settings.backup.opml."+action+"/"+selectedID {
					t.Fatal("confirmation did not start the selected backup action")
				}
				loading, row := 0, 0
				for _, button := range tt.AccessAll() {
					if button.Role == ui.RoleButton && button.Name == v.text("settings.backup.opml."+action) {
						row++
					}
					if button.Role == ui.RoleButton && button.Busy {
						loading++
						if button.Name != v.text("settings.backup.opml."+action) || !button.Disabled || row != 2 {
							t.Fatal("loading moved to a different backup row or action")
						}
					}
				}
				if loading != 1 {
					t.Fatal("confirmation did not load only the selected action button")
				}
				// This fixture has no WebDAV configuration: the operation must fail via toast.
				next()
				tt.Frame()
				if v.settingsPage.busy || v.settingsPage.action != "" || v.settingsPage.error == "" {
					t.Fatal("failed backup action did not restore the idle state")
				}
				if _, ok := tt.AccessByRole(ui.RoleAlert, v.settingsPage.error); !ok {
					t.Fatal("failed backup action did not produce a toast")
				}
			})
		}
	}
}

func TestSettingsMessageDialogUsesSettingsWindowParent(t *testing.T) {
	parent, settings := &mygo.Window{}, &mygo.Window{}
	for _, test := range []struct {
		name     string
		settings *mygo.Window
		want     *mygo.Window
	}{
		{name: "settings", settings: settings, want: settings},
		{name: "main-window-fallback", want: parent},
	} {
		t.Run(test.name, func(t *testing.T) {
			failure := errors.New("native dialog failed")
			w := childWindows{parent: parent, settings: test.settings}
			w.message = func(options mygo.MessageOptions) (mygo.MessageResult, error) {
				if options.Parent != test.want {
					t.Fatal("message dialog is not parented to the settings window")
				}
				return mygo.MessageResult{Button: 1}, failure
			}
			result, err := w.settingsMessage(mygo.MessageOptions{})
			if result.Button != 1 || !errors.Is(err, failure) {
				t.Fatal("native dialog result or error was discarded")
			}
		})
	}
}
