package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/clip-rss/clip/internal/opmlbackup"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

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
				tt := ui.NewTester(v.nativeSettingsFields, 820, 1600)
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
				if calls != 1 || v.settingsPage.confirmAction != "" || tt.HasText(v.text("native.confirmCloudRestore")) || tt.HasText(v.text("native.confirmCloudDelete")) {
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
