package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/egoist/mygo/ui"
)

func TestSettingsOPMLMenuRoutesLocalFileAndRemoteWindow(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		t.Run(language, func(t *testing.T) {
			v, _ := actionFixture(t)
			v.settings.Language, v.settingsPage.tab = language, "data"
			local, remote := 0, 0
			v.importSource = func(got string) (string, error) {
				if got != language {
					t.Fatalf("file picker language = %q", got)
				}
				local++
				return "", nil
			}
			v.showRemoteOPMLWindow = func() { remote++ }
			tt := ui.NewTester(v.nativeSettingsFields, 820, 600)
			if tt.HasText(v.text("settings.data.importUrlLabel")) || tt.HasText(v.text("settings.data.importUrlDesc")) {
				t.Fatal("remote URL remains in data settings")
			}
			for _, choice := range []string{"settings.data.importLocal", "native.remoteOPML"} {
				menu, ok := tt.AccessByRole(ui.RoleMenuButton, v.text("settings.data.import"))
				if !ok {
					t.Fatal("OPML import menu missing")
				}
				tt.ClickAt(menu.Bounds.X+menu.Bounds.W/2, menu.Bounds.Y+menu.Bounds.H/2)
				if !slices.Equal(tt.Menu(), []string{v.text("settings.data.importLocal"), v.text("native.remoteOPML")}) {
					t.Fatalf("unexpected import menu: %v", tt.Menu())
				}
				if err := tt.ChooseMenuItem(v.text(choice)); err != nil {
					t.Fatal(err)
				}
			}
			if local != 1 || remote != 1 || !v.remoteOPML.open || v.importing {
				t.Fatal("menu did not route to file picker and native remote window")
			}
		})
	}
}

func TestSettingsOPMLMenuImportsLocalFile(t *testing.T) {
	v, next := actionFixture(t)
	v.settingsPage.tab = "data"
	path := filepath.Join(t.TempDir(), "input.opml")
	if err := os.WriteFile(path, []byte(`<opml version="2.0"><body><outline text="Local" type="rss" xmlUrl="https://example.test/local"/></body></opml>`), 0600); err != nil {
		t.Fatal(err)
	}
	v.importSource = func(string) (string, error) { return path, nil }
	tt := ui.NewTester(v.nativeSettingsFields, 820, 600)
	menu, _ := tt.AccessByRole(ui.RoleMenuButton, v.text("settings.data.import"))
	tt.ClickAt(menu.Bounds.X+menu.Bounds.W/2, menu.Bounds.Y+menu.Bounds.H/2)
	if err := tt.ChooseMenuItem(v.text("settings.data.importLocal")); err != nil {
		t.Fatal(err)
	}
	if !v.importing {
		t.Fatal("local file import did not start")
	}
	tt.Frame()
	menu, ok := tt.AccessByRole(ui.RoleMenuButton, v.text("settings.data.import"))
	if !ok || !menu.Busy || !menu.Disabled {
		t.Fatalf("local file import menu did not show its loading state: %+v, found=%t", menu, ok)
	}
	if tt.HasText(v.text("settings.data.importProgress")) {
		t.Fatal("local file import displayed a loading toast")
	}
	next()
	if v.importing || len(v.feeds) != 2 || v.remoteOPML.open {
		t.Fatal("local file menu changed existing import behavior")
	}
}

func TestRemoteOPMLDialogImportsAndKeepsFailedAddressForRetry(t *testing.T) {
	v, next := actionFixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/failed" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, `<opml version="2.0"><body><outline text="Remote folder"><outline text="Remote" type="rss" xmlUrl="https://example.test/remote"/></outline></body></opml>`)
	}))
	defer server.Close()
	v.openRemoteOPML()
	v.remoteOPML.url = server.URL + "/failed"
	closed := 0
	v.closeRemoteOPMLWindow = func() { closed++ }
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Padding(24).Children(func() { v.remoteOPMLFields(c) }) }, 600, 380)
	clickSettingsButton(t, tt, v.text("settings.data.import"))
	if !v.remoteOPML.busy || !v.settingsPage.busy {
		t.Fatal("remote import did not disable conflicting operations")
	}
	importButton, ok := tt.AccessByRole(ui.RoleButton, v.text("settings.data.import"))
	if !ok || !importButton.Busy || !importButton.Disabled {
		t.Fatal("remote import button did not show its loading state")
	}
	if tt.HasText(v.text("settings.data.importProgress")) {
		t.Fatal("remote import displayed a loading toast")
	}
	next()
	tt.Frame()
	if !v.remoteOPML.open || v.remoteOPML.busy || v.settingsPage.busy || v.remoteOPML.url != server.URL+"/failed" || closed != 0 || !tt.HasText(v.remoteOPML.error) || v.remoteOPML.error == "" {
		t.Fatal("failure closed the dialog, lost the address or hid the error")
	}
	v.remoteOPML.url = "  " + server.URL + "/feeds.opml  "
	tt.Frame()
	clickSettingsButton(t, tt, v.text("settings.data.import"))
	next()
	if v.remoteOPML.open || v.remoteOPML.busy || v.settingsPage.busy || closed != 1 || len(v.feeds) != 2 || len(v.categories) != 1 || v.settingsPage.feedback.key != "native.importedFeeds" {
		t.Fatal("remote import did not refresh subscriptions and close the dialog")
	}
}

func TestRemoteOPMLDialogCloseRejectsQueuedResult(t *testing.T) {
	v, _ := actionFixture(t)
	v.requests.Close()
	queue := make(chan func(), 1)
	v.requests = clipruntime.NewReaderRequests(context.Background(), v.services, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, fn func()) error { queue <- fn; return nil }})
	t.Cleanup(v.requests.Close)
	v.openRemoteOPML()
	v.remoteOPML.url = "invalid-url"
	v.importRemoteOPML()
	select {
	case apply := <-queue:
		v.closeRemoteOPML()
		v.openRemoteOPML()
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("remote validation result did not dispatch")
	}
	if !v.remoteOPML.open || v.remoteOPML.busy || v.settingsPage.busy || v.remoteOPML.error != "" {
		t.Fatal("closed dialog accepted stale import feedback")
	}
}

func TestRemoteOPMLDialogCloseCancelsDownload(t *testing.T) {
	for _, closeSettings := range []bool{false, true} {
		t.Run(fmt.Sprint(closeSettings), func(t *testing.T) {
			v, _ := actionFixture(t)
			started, cancelled := make(chan struct{}), make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(started)
				<-r.Context().Done()
				close(cancelled)
			}))
			defer server.Close()
			v.openRemoteOPML()
			v.remoteOPML.url = server.URL
			v.importRemoteOPML()
			defer v.closeRemoteOPML()
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("remote download did not start")
			}
			if closeSettings {
				v.closeSettingsPage()
			} else {
				v.closeRemoteOPML()
			}
			select {
			case <-cancelled:
			case <-time.After(5 * time.Second):
				t.Fatal("closing the window did not cancel remote download")
			}
			if v.remoteOPML.open || v.remoteOPML.busy || v.settingsPage.busy {
				t.Fatal("closed window retained busy state")
			}
		})
	}
}

func TestRemoteOPMLDialogLayoutAndEmptyAddress(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			t.Run(fmt.Sprintf("%s/%g", language, zoom), func(t *testing.T) {
				v, _ := actionFixture(t)
				v.settings.Language = language
				v.openRemoteOPML()
				v.remoteOPML.url = "  "
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetZoom(zoom)
					ui.Column(c).Fill().Children(func() {
						ui.Box(c).FillWidth().Height(48).Shrink(0)
						childWindowContent(c, "native.remoteOPMLTitle", v.remoteOPMLFields)
					})
				}, 600, 380)
				input, ok := tt.AccessByRole(ui.RoleTextField, v.text("settings.data.importUrlLabel"))
				button, buttonOK := tt.AccessByRole(ui.RoleButton, v.text("settings.data.import"))
				if !ok || !buttonOK || !button.Disabled || input.Bounds.W <= 0 || input.Bounds.Y+input.Bounds.H > button.Bounds.Y || button.Bounds.Y+button.Bounds.H > 380 {
					t.Fatal("remote address or import button is missing, clipped or enabled for a blank address")
				}
				if err := tt.Click(v.text("native.cancel")); err != nil {
					t.Fatal(err)
				}
				if v.remoteOPML.open {
					t.Fatal("cancel button did not close dialog")
				}
			})
		}
	}
}
