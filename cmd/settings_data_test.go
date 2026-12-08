package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestDataActionsRequireNativeDialogConfirmation(t *testing.T) {
	for _, action := range []struct{ name, buttonKey, titleKey, messageKey, confirmKey, successKey string }{
		{"clear-cache", "settings.data.clearCacheBtn", "settings.data.clearCache", "settings.data.clearCacheDesc", "settings.data.clearCacheConfirm", "native.cacheCleared"},
		{"restore-db", "settings.data.restoreBtn", "settings.data.restore", "native.confirmDatabaseRestore", "settings.data.restoreBtn", "native.restoreRestart"},
	} {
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
			t.Run(action.name+"/"+test.name, func(t *testing.T) {
				v, next := actionFixture(t)
				v.settings.Language, v.settingsPage.tab = "zh", "data"
				cachedID, unreadID := v.items[0].ID, v.items[1].ID
				if err := v.services.Store.MarkItemAsRead(cachedID); err != nil {
					t.Fatal(err)
				}
				backupPath := filepath.Join(t.TempDir(), "backup.db")
				confirmed := test.button == 1 && test.err == nil
				if action.name == "restore-db" && confirmed {
					if err := v.services.Store.BackupTo(backupPath); err != nil {
						t.Fatal(err)
					}
				}
				var pickerCalls atomic.Int32
				platform := &nativePlatform{open: func(mygo.OpenDialogOptions) ([]string, error) {
					pickerCalls.Add(1)
					return []string{backupPath}, nil
				}}
				service := api.NewSettingsServiceWithPlatform(v.services.Store, nil, platform)
				t.Cleanup(func() { api.StopSettingsRequests(service) })
				v.services.Business.Settings = service
				calls := 0
				v.showSettingsMessage = func(options mygo.MessageOptions) (mygo.MessageResult, error) {
					calls++
					if options.Title != v.text(action.titleKey) || options.Message != v.text(action.messageKey) || options.Type != mygo.MessageWarning {
						t.Fatalf("dialog does not describe the data action: %+v", options)
					}
					if !slices.Equal(options.Buttons, []string{v.text("native.cancel"), v.text(action.confirmKey)}) || options.DefaultButton != 0 || options.CancelButton != 0 || !slices.Equal(options.DestructiveButtons, []int{1}) {
						t.Fatalf("dialog confirmation or cancellation buttons are incorrect: %+v", options)
					}
					stats, err := service.GetCacheStats()
					if err != nil || stats.CacheCount != 1 || pickerCalls.Load() != 0 || v.settingsPage.busy {
						t.Fatal("data operation started before confirmation")
					}
					return mygo.MessageResult{Button: test.button}, test.err
				}
				tt := ui.NewTester(v.nativeSettingsFields, 820, 1000)
				clickSettingsButton(t, tt, v.text(action.buttonKey))
				tt.Frame()
				if calls != 1 || v.settingsPage.confirmAction != "" {
					t.Fatal("data action did not use a native message dialog")
				}
				if _, ok := tt.AccessByRole(ui.RoleButton, v.text("native.confirm")); ok {
					t.Fatal("data action still rendered an inline confirmation")
				}
				if !confirmed {
					stats, err := service.GetCacheStats()
					if err != nil || stats.CacheCount != 1 || pickerCalls.Load() != 0 || v.settingsPage.busy || v.settingsPage.action != "" {
						t.Fatal("cancel or dialog error started a data operation")
					}
					if test.err != nil {
						if _, ok := tt.AccessByRole(ui.RoleAlert, test.err.Error()); !ok {
							t.Fatal("dialog error did not produce a toast")
						}
					} else if v.settingsPage.error != "" || v.settingsPage.feedback.key != "" {
						t.Fatal("canceling the dialog produced feedback")
					}
					return
				}
				button, ok := tt.AccessByRole(ui.RoleButton, v.text(action.buttonKey))
				if !ok || !button.Busy || !button.Disabled || !v.settingsPage.busy || v.settingsPage.action != action.buttonKey {
					t.Fatal("confirmed action did not show loading on its button")
				}
				if _, ok := tt.AccessByRole(ui.RoleButton, v.text("reader.lightbox.close")); ok {
					t.Fatal("pending action displayed a toast")
				}
				next()
				tt.Frame()
				if v.settingsPage.busy || v.settingsPage.action != "" || v.settingsPage.error != "" || v.settingsPage.feedback.key != action.successKey {
					t.Fatalf("data action did not complete successfully: %+v", v.settingsPage)
				}
				message := v.settingsPage.feedback.text(v.settings.Language)
				if _, ok := tt.AccessByRole(ui.RoleStatus, message); !ok {
					t.Fatal("completed action did not show a result toast")
				}
				if _, err := v.services.Store.GetItem(unreadID); err != nil {
					t.Fatal("data action changed an unread article")
				}
				if action.name == "clear-cache" {
					if _, err := v.services.Store.GetItem(cachedID); !errors.Is(err, store.ErrItemNotFound) || v.settingsPage.cache.CacheCount != 0 || v.settingsPage.feedback.parameters["count"] != "1" {
						t.Fatal("confirmed cleanup did not remove the cache and update its statistics")
					}
				} else {
					if pickerCalls.Load() != 1 {
						t.Fatal("confirmed restore did not open the file picker once")
					}
					if _, err := os.Stat(v.services.Store.Path() + ".pending"); err != nil {
						t.Fatal("confirmed restore did not stage the selected backup")
					}
					if _, err := v.services.Store.GetItem(cachedID); err != nil {
						t.Fatal("restore replaced the live database before restart")
					}
				}
			})
		}
	}
}

func TestConfirmedDatabaseRestoreHandlesPickerCancelAndError(t *testing.T) {
	for _, failure := range []error{nil, errors.New("backup picker unavailable")} {
		name := "cancel"
		if failure != nil {
			name = "error"
		}
		t.Run(name, func(t *testing.T) {
			v, next := actionFixture(t)
			v.settingsPage.tab = "data"
			platform := &nativePlatform{open: func(mygo.OpenDialogOptions) ([]string, error) { return nil, failure }}
			service := api.NewSettingsServiceWithPlatform(v.services.Store, nil, platform)
			t.Cleanup(func() { api.StopSettingsRequests(service) })
			v.services.Business.Settings = service
			v.showSettingsMessage = func(mygo.MessageOptions) (mygo.MessageResult, error) { return mygo.MessageResult{Button: 1}, nil }
			tt := ui.NewTester(v.nativeSettingsFields, 820, 1000)
			clickSettingsButton(t, tt, v.text("settings.data.restoreBtn"))
			next()
			tt.Frame()
			if v.settingsPage.busy || v.settingsPage.action != "" || v.settingsPage.feedback.key != "" {
				t.Fatal("picker cancel or error left the restore busy or showed a success toast")
			}
			if _, err := os.Stat(v.services.Store.Path() + ".pending"); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("picker cancel or error staged a database restore")
			}
			if failure != nil {
				if _, ok := tt.AccessByRole(ui.RoleAlert, failure.Error()); !ok {
					t.Fatal("picker error did not show an error toast")
				}
			} else if v.settingsPage.error != "" {
				t.Fatal("picker cancellation showed an error")
			}
		})
	}
}
