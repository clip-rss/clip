package main

import (
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSettingsFeedbackDoesNotMoveControls(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, tab := range []string{"proxy", "backup", "data", "about"} {
			t.Run(language+"/"+tab, func(t *testing.T) {
				v, _ := actionFixture(t)
				v.settings.Language, v.settingsPage.tab = language, tab
				tt := ui.NewTester(v.nativeSettingsFields, 900, 600)
				body, _ := tt.AccessByRole(ui.RoleScroll, v.text("settings.tabs."+tab))
				controlKey := map[string]string{"proxy": "settings.proxy.testBtn", "backup": "settings.backup.webdav.test", "data": "settings.data.export", "about": "settings.about.links.sourceCode"}[tab]
				before, ok := tt.AccessByRole(ui.RoleButton, v.text(controlKey))
				if !ok {
					t.Fatal("settings action missing")
				}
				failure := strings.Repeat("远程连接失败 / Detailed connection failure. ", 100)
				v.setSettingsError(failure)
				tt.Frame()
				tt.Advance(150 * time.Millisecond)
				after, _ := tt.AccessByRole(ui.RoleButton, v.text(controlKey))
				afterBody, _ := tt.AccessByRole(ui.RoleScroll, v.text("settings.tabs."+tab))
				if before.Bounds != after.Bounds || body.Bounds != afterBody.Bounds {
					t.Fatal("feedback moved settings controls or resized the scrolling body")
				}
				alert, ok := tt.AccessByRole(ui.RoleAlert, failure)
				if !ok || alert.Bounds.H > 110 || alert.Bounds.Y > 72 {
					t.Fatal("full error is not exposed by a compact toast near the window top")
				}
				if err := tt.Click(v.text("reader.lightbox.close")); err != nil {
					t.Fatal(err)
				}
				tt.Advance(time.Second)
				if _, ok := tt.AccessByRole(ui.RoleAlert, failure); ok {
					t.Fatal("dismissed error remained visible or reopened")
				}
				v.setSettingsError(failure)
				tt.Frame()
				if _, ok := tt.AccessByRole(ui.RoleAlert, failure); !ok {
					t.Fatal("a new action with the same error did not show another toast")
				}
				v.setSettingsMessage(feedbackMessage{key: "settings.proxy.saved"})
				tt.Frame()
				if _, ok := tt.AccessByRole(ui.RoleStatus, v.text("settings.proxy.saved")); !ok {
					t.Fatal("success toast missing")
				}
			})
		}
	}
}

func TestProxyValidationAndSaveUseToast(t *testing.T) {
	v, _ := actionFixture(t)
	v.settingsPage.tab = "proxy"
	tt := ui.NewTester(v.nativeSettingsFields, 900, 600)
	clickSettingsButton(t, tt, v.text("settings.proxy.testBtn"))
	if _, ok := tt.AccessByRole(ui.RoleAlert, v.text("settings.proxy.error")); !ok {
		t.Fatal("invalid proxy did not show an error toast")
	}
	v.settingsPage.proxyHost, v.settingsPage.proxyPort = "127.0.0.1", "8080"
	clickSettingsButton(t, tt, v.text("settings.proxy.save"))
	if _, ok := tt.AccessByRole(ui.RoleStatus, v.text("settings.proxy.saved")); !ok {
		t.Fatal("proxy save did not show a success toast")
	}
	tt.Advance(5 * time.Second)
	if _, ok := tt.AccessByRole(ui.RoleStatus, v.text("settings.proxy.saved")); ok {
		t.Fatal("completed result did not dismiss automatically")
	}
	clickSettingsButton(t, tt, v.text("settings.proxy.save"))
	if err := tt.Click(v.text("reader.lightbox.close")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(150 * time.Millisecond)
	clickSettingsButton(t, tt, v.text("settings.proxy.save"))
	if _, ok := tt.AccessByRole(ui.RoleStatus, v.text("settings.proxy.saved")); !ok {
		t.Fatal("repeating a successful save did not show feedback")
	}
}

func TestSettingsOperationLoadsButtonAndToastsFailureAndCancellation(t *testing.T) {
	v, next := actionFixture(t)
	v.settingsPage.tab = "proxy"
	tt := ui.NewTester(v.nativeSettingsFields, 900, 600)
	failure := errors.New("fixture proxy connection failure")
	v.settingsOperation("settings.proxy.testBtn", func(context.Context) (feedbackMessage, error) {
		return feedbackMessage{key: "settings.proxy.success"}, failure
	}, nil)
	tt.Frame()
	tt.Advance(6 * time.Second)
	button, ok := tt.AccessByRole(ui.RoleButton, v.text("settings.proxy.testBtn"))
	if !ok || !button.Busy || !button.Disabled {
		t.Fatal("proxy test button is not loading and disabled while pending")
	}
	if tt.HasText(v.text("native.settingsWorking")) {
		t.Fatal("pending operation showed a loading message outside its button")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, v.text("native.cancel")); ok {
		t.Fatal("proxy test exposed a cancel button")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, v.text("reader.lightbox.close")); ok {
		t.Fatal("pending operation displayed a toast")
	}
	next()
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleAlert, failure.Error()); !ok {
		t.Fatal("failed operation did not show an error toast")
	}
	button, _ = tt.AccessByRole(ui.RoleButton, v.text("settings.proxy.testBtn"))
	if button.Busy || button.Disabled {
		t.Fatal("completed proxy test did not restore the button")
	}
	if _, ok := tt.AccessByRole(ui.RoleStatus, v.text("settings.proxy.success")); ok {
		t.Fatal("failed operation displayed a success toast")
	}
	v.settingsPage.tab = "data"
	v.settingsOperation("settings.data.clearCacheBtn", func(context.Context) (feedbackMessage, error) {
		return feedbackMessage{key: "settings.data.exportSuccess"}, nil
	}, nil)
	tt.Frame()
	clickSettingsButton(t, tt, v.text("native.cancel"))
	next()
	tt.Frame()
	if v.settingsPage.busy {
		t.Fatal("canceled operation remained busy")
	}
	if _, ok := tt.AccessByRole(ui.RoleStatus, v.text("native.settingsCanceled")); !ok {
		t.Fatal("canceled operation did not show its toast")
	}
	if _, ok := tt.AccessByRole(ui.RoleStatus, v.text("settings.data.exportSuccess")); ok {
		t.Fatal("queued success replaced the cancellation toast")
	}
}

func TestSettingsAsyncButtonsShowLoadingWithoutToast(t *testing.T) {
	for _, test := range []struct{ tab, action, label string }{
		{"proxy", "settings.proxy.testBtn", "settings.proxy.testBtn"},
		{"ai", "settings.ai.test", "settings.ai.test"},
		{"backup", "settings.backup.webdav.test", "settings.backup.webdav.test"},
		{"backup", "settings.backup.opml.refresh", "settings.backup.opml.refresh"},
		{"backup", "settings.backup.opml.backupNow", "settings.backup.opml.backupNow"},
		{"data", "settings.data.export", "settings.data.export"},
		{"data", "settings.data.clearCacheBtn", "settings.data.clearCacheBtn"},
		{"data", "settings.data.backupBtn", "settings.data.backupBtn"},
		{"data", "settings.data.restoreBtn", "settings.data.restoreBtn"},
		{"about", "native.viewChangelog", "native.viewChangelog"},
	} {
		t.Run(test.action, func(t *testing.T) {
			v, _ := actionFixture(t)
			v.settingsPage.tab, v.settingsPage.action, v.settingsPage.busy = test.tab, test.action, true
			tt := ui.NewTester(v.nativeSettingsFields, 900, 1000)
			loadingCount, correctButton := 0, false
			for _, button := range tt.AccessAll() {
				if button.Role == ui.RoleButton && button.Busy {
					loadingCount++
					correctButton = button.Name == v.text(test.label) && button.Disabled
				}
			}
			if loadingCount != 1 || !correctButton {
				t.Fatalf("loading should appear only on the initiating button: count=%d, correct=%t", loadingCount, correctButton)
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, v.text("reader.lightbox.close")); ok {
				t.Fatal("loading displayed a toast")
			}
			switch test.action {
			case "settings.proxy.testBtn", "settings.ai.test", "settings.backup.webdav.test", "settings.backup.opml.refresh", "settings.data.restoreBtn", "settings.data.export", "settings.data.backupBtn":
				if _, ok := tt.AccessByRole(ui.RoleButton, v.text("native.cancel")); ok {
					t.Fatal("operation that hides the top cancel button exposed one")
				}
			}
		})
	}
}

func TestSettingsToastReviewImages(t *testing.T) {
	directory := os.Getenv("CLIP_SETTINGS_TOAST_REVIEW_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_SETTINGS_TOAST_REVIEW_IMAGES to render toast review images")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	v, _ := actionFixture(t)
	v.settings.Language, v.settingsPage.tab = "zh", "proxy"
	tt := ui.NewTester(v.nativeSettingsFields, 900, 600)
	for _, state := range []string{"before", "loading", "success", "error"} {
		switch state {
		case "loading":
			v.settingsPage.busy, v.settingsPage.action = true, "settings.proxy.testBtn"
		case "success":
			v.settingsPage.busy, v.settingsPage.action = false, ""
			v.setSettingsMessage(feedbackMessage{key: "settings.proxy.success"})
		case "error":
			v.setSettingsError(v.text("settings.proxy.failed") + "：连接超时，请检查代理地址和端口")
		}
		tt.Frame()
		tt.Advance(150 * time.Millisecond)
		file, err := os.Create(filepath.Join(directory, "proxy-"+state+".png"))
		if err != nil {
			t.Fatal(err)
		}
		encodeErr, closeErr := png.Encode(file, tt.Image()), file.Close()
		if encodeErr != nil || closeErr != nil {
			t.Fatalf("toast image: %v %v", encodeErr, closeErr)
		}
	}
}
