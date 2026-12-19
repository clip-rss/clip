package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/nativeupdate"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestUpdateRestartArgsOnlyReplayIsolatedDirectory(t *testing.T) {
	if args := updateRestartArgs(`C:\Users\example\AppData\Roaming\clip`, false); len(args) != 0 {
		t.Fatalf("production restart replayed a data directory: %v", args)
	}
	args := updateRestartArgs(`D:\review\copy`, true)
	if len(args) != 2 || args[0] != "-data-dir" || args[1] != `D:\review\copy` {
		t.Fatalf("isolated restart lost its data directory: %v", args)
	}
}

func TestUpdateCancellationAndExitDisposeQueuedResources(t *testing.T) {
	for _, closeApp := range []bool{false, true} {
		t.Run(map[bool]string{false: "window cancel", true: "app exit"}[closeApp], func(t *testing.T) {
			queue := make(chan func(), 1)
			host := clipruntime.HostFuncs{UpdateFn: func(_ context.Context, apply func()) error { queue <- apply; return nil }}
			u := newNativeUpdates(context.Background(), nil, &nativeupdate.Service{Directory: t.TempDir()}, host, nil)
			defer u.Close()
			var applied, disposed atomic.Int32
			u.run(func(context.Context) (updateResult, error) {
				return updateResult{apply: func() { applied.Add(1) }, discard: func() { disposed.Add(1) }}, nil
			})
			var apply func()
			select {
			case apply = <-queue:
			case <-time.After(2 * time.Second):
				t.Fatal("result did not queue")
			}
			if closeApp {
				u.Close()
			} else {
				u.cancelOperation()
			}
			if disposed.Load() != 1 {
				t.Fatal("cancellation did not dispose queued payload")
			}
			apply()
			if applied.Load() != 0 || disposed.Load() != 1 {
				t.Fatal("stale result applied or resource disposed twice")
			}
		})
	}
}

func TestExternalInstallerRechecksChecksumAndKeepsLaunchedFile(t *testing.T) {
	for _, mutated := range []bool{false, true} {
		t.Run(map[bool]string{false: "launch", true: "mutated"}[mutated], func(t *testing.T) {
			v, _ := actionFixture(t)
			root := t.TempDir()
			dir, err := os.MkdirTemp(root, ".clip-download-")
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "clip-windows-amd64-installer.exe")
			payload := []byte("MZ installer fixture")
			sum := sha256.Sum256(payload)
			if mutated {
				payload = []byte("changed")
			}
			_ = os.WriteFile(path, payload, 0600)
			queue := make(chan func(), 1)
			u := newNativeUpdates(context.Background(), v, &nativeupdate.Service{Directory: root}, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, fn func()) error { queue <- fn; return nil }}, []string{"-data-dir", root})
			u.staged = path
			u.release = &nativeupdate.Release{Asset: nativeupdate.Asset{Name: filepath.Base(path)}, SHA256: hex.EncodeToString(sum[:])}
			opened := false
			u.openInstaller = func(string) error { opened = true; return nil }
			u.install()
			select {
			case apply := <-queue:
				apply()
			case <-time.After(2 * time.Second):
				t.Fatal("installer verification did not finish")
			}
			if opened == mutated {
				t.Fatal("installer checksum did not control launch")
			}
			u.Close()
			_, err = os.Stat(path)
			if !mutated && err != nil {
				t.Fatal("running installer file was removed on exit")
			}
			if mutated && !errors.Is(err, os.ErrNotExist) {
				t.Fatal("rejected installer was retained")
			}
		})
	}
}

func TestSilentUpdateCheckDoesNotDownloadOrNotify(t *testing.T) {
	for _, test := range []struct {
		name, tag, state string
		status           int
		available        bool
	}{
		{name: "current", tag: "v0.9.0", state: "updater.upToDate"},
		{name: "newer", tag: "v0.10.0", state: "updater.updateAvailable", available: true},
		{name: "unreachable", status: http.StatusServiceUnavailable, state: "updater.updateFailed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if test.status != 0 {
					w.WriteHeader(test.status)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]string{"tag_name": test.tag})
			}))
			defer server.Close()
			view := &runtimeView{}
			view.showSettingsMessage = func(mygo.MessageOptions) (mygo.MessageResult, error) {
				t.Fatal("silent check opened a message box")
				return mygo.MessageResult{}, nil
			}
			queue := make(chan func(), 1)
			u := newNativeUpdates(context.Background(), view, &nativeupdate.Service{Client: server.Client(), Endpoint: server.URL, CurrentVersion: "0.9.0", Directory: t.TempDir()}, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, apply func()) error { queue <- apply; return nil }}, nil)
			defer u.Close()
			u.show = func() { t.Fatal("silent check opened window") }
			u.CheckSilent()
			select {
			case apply := <-queue:
				apply()
			case <-time.After(2 * time.Second):
				t.Fatal("check did not complete")
			}
			if u.ConfirmedNoUpdate() != (test.state == "updater.upToDate") || u.updateAvailable != test.available || u.busy || u.staged != "" || u.state != test.state {
				t.Fatalf("unexpected silent check state: %s, update available: %t", u.state, u.updateAvailable)
			}
			if message := view.statusText(); message != "" {
				t.Fatalf("silent check showed a toast: %q", message)
			}
			files, err := os.ReadDir(u.source.Directory)
			if err != nil || len(files) != 0 {
				t.Fatalf("checking affected download directory: %v, %v", files, err)
			}
		})
	}
}

func TestAboutUpdateCheckShowsOnlyTheResult(t *testing.T) {
	for _, test := range []struct {
		name, tag, message string
		silent, open       bool
		status             int
		kind               mygo.MessageType
	}{
		{name: "current", tag: "v0.9.0", message: "updater.upToDate", kind: mygo.MessageInfo},
		{name: "joins startup check", tag: "v0.9.0", silent: true, message: "updater.upToDate", kind: mygo.MessageInfo},
		{name: "newer without package", tag: "v0.10.0", open: true},
		{name: "request failed", status: http.StatusServiceUnavailable, message: "updater.errorOccurred", kind: mygo.MessageError},
	} {
		t.Run(test.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if test.status != 0 {
					w.WriteHeader(test.status)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]string{"tag_name": test.tag})
			}))
			defer server.Close()
			view, _ := actionFixture(t)
			view.settings.Language = "en"
			var messages []mygo.MessageOptions
			view.showSettingsMessage = func(options mygo.MessageOptions) (mygo.MessageResult, error) {
				messages = append(messages, options)
				return mygo.MessageResult{}, nil
			}
			queue := make(chan func(), 1)
			source := &nativeupdate.Service{Client: server.Client(), Endpoint: server.URL, CurrentVersion: "0.9.0", Directory: t.TempDir()}
			controller := newNativeUpdates(context.Background(), view, source, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, apply func()) error { queue <- apply; return nil }}, nil)
			defer controller.Close()
			view.updater = controller
			api.ConfigureSystemUpdates(view.services.Business.System, controller)
			opened := 0
			controller.show = func() { opened++ }
			if test.silent {
				controller.CheckSilent()
			}
			tt := ui.NewTester(view.settingsAbout, 680, 480)
			if err := tt.Click(view.text("settings.about.checkUpdate")); err != nil {
				t.Fatal(err)
			}
			if !controller.busy || opened != 0 || len(messages) != 0 || !tt.HasText(view.text("updater.checking")) {
				t.Fatal("manual check did not start immediately or showed UI before the result")
			}
			select {
			case apply := <-queue:
				apply()
			case <-time.After(2 * time.Second):
				t.Fatal("check result did not arrive")
			}
			if requests.Load() != 1 || controller.busy || controller.ConfirmedNoUpdate() != (test.kind == mygo.MessageInfo) {
				t.Fatalf("unexpected check result: requests=%d, state=%s", requests.Load(), controller.state)
			}
			if test.open {
				if opened != 1 || len(messages) != 0 || controller.release == nil || controller.release.Version != "0.10.0" {
					t.Fatalf("new release did not open its details: opened=%d, messages=%+v", opened, messages)
				}
			} else if opened != 0 || len(messages) != 1 || messages[0].Type != test.kind || messages[0].Message != view.text(test.message) {
				t.Fatalf("wrong native check result: opened=%d, messages=%+v", opened, messages)
			}
			tt.Frame()
			if !tt.HasText(view.text("settings.about.checkUpdate")) {
				t.Fatal("check button did not recover after the result")
			}
		})
	}
}

func TestNativeUpdateDialogShowsReleaseMetadataAndMarkdown(t *testing.T) {
	const releaseURL = "https://github.com/clip-rss/clip/releases/tag/v0.10.0"
	view := &runtimeView{settings: store.Settings{Language: "en", LiquidGlass: true}}
	queue := make(chan func(), 1)
	controller := newNativeUpdates(context.Background(), view, &nativeupdate.Service{CurrentVersion: "0.9.0"},
		clipruntime.HostFuncs{UpdateFn: func(_ context.Context, apply func()) error { queue <- apply; return nil }}, nil)
	defer controller.Close()
	controller.finishCheck(&nativeupdate.Release{
		Version: "0.10.0", URL: releaseURL, PublishedAt: time.Date(2026, 11, 30, 14, 30, 0, 0, time.UTC),
		Notes: "## Changes\n\n- Fixed **reading mode**\n- See [details](/clip-rss/clip/issues/7)\n\n" + strings.Repeat("Long release note paragraph.\n\n", 30),
	}, nil)
	tt := ui.NewTester(func(c *ui.Context) { childWindowContent(c, "native.updateTitle", controller.render) }, 520, 372)
	for _, text := range []string{"Current version", "0.9.0", "Latest version", "0.10.0", "Release date", "2026-11-30", "Changes", "Fixed reading mode"} {
		if !tt.HasText(text) {
			t.Fatalf("update dialog did not render %q: %q", text, tt.Texts())
		}
	}
	if tt.HasText("## Changes") || tt.HasText("**reading mode**") || tt.HasText(view.text("settings.about.checkUpdate")) {
		t.Fatal("dialog shows raw Markdown or the old check button")
	}
	if directory := os.Getenv("CLIP_UPDATE_REVIEW_IMAGES"); directory != "" {
		if err := os.MkdirAll(directory, 0755); err != nil {
			t.Fatal(err)
		}
		file, err := os.Create(filepath.Join(directory, "release-details.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(png.Encode(file, tt.Image()), file.Close()); err != nil {
			t.Fatal(err)
		}
	}
	for _, label := range []string{"details", view.text("updater.githubReleases"), view.text("native.downloadUpdate")} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("action %s is not reachable: %v", label, err)
		}
	}
	if urls := tt.OpenedURLs(); len(urls) != 2 || urls[0] != "https://github.com/clip-rss/clip/issues/7" || urls[1] != releaseURL {
		t.Fatalf("unexpected release links: %v", urls)
	}
	select {
	case apply := <-queue:
		apply()
	case <-time.After(2 * time.Second):
		t.Fatal("download did not start")
	}
	if controller.errorKey != "updater.errors.noAssets" || controller.release == nil {
		t.Fatal("unavailable download discarded the release or hid the reason")
	}
}

func TestNativeUpdateDialogLaterButtonClosesWindow(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		t.Run(language, func(t *testing.T) {
			view := &runtimeView{settings: store.Settings{Language: language, LiquidGlass: true}}
			controller := newNativeUpdates(context.Background(), view, &nativeupdate.Service{CurrentVersion: "0.9.0"},
				clipruntime.HostFuncs{UpdateFn: func(context.Context, func()) error { return nil }}, nil)
			defer controller.Close()
			controller.finishCheck(&nativeupdate.Release{Version: "0.10.0"}, nil)
			closed := 0
			controller.close = func() { closed++ }
			tt := ui.NewTester(func(c *ui.Context) { childWindowContent(c, "native.updateTitle", controller.render) }, 520, 372)
			label := view.text("updater.later")
			if err := tt.Click(label); err != nil {
				t.Fatalf("later action %q is not reachable: %v", label, err)
			}
			if closed != 1 {
				t.Fatalf("later button closed the window %d times, want 1", closed)
			}
			if controller.release == nil || controller.state != "updater.updateAvailable" {
				t.Fatal("later button discarded the available update")
			}
		})
	}
}

func TestUpdaterRejectsUnavailableHostAndKeepsVerifiedDownload(t *testing.T) {
	root := t.TempDir()
	dir, err := os.MkdirTemp(root, ".clip-download-")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "clip.exe")
	_ = os.WriteFile(path, []byte("fixture"), 0600)
	host := clipruntime.HostFuncs{UpdateFn: func(context.Context, func()) error { return errors.New("closed host") }}
	u := newNativeUpdates(context.Background(), nil, &nativeupdate.Service{Directory: root}, host, nil)
	defer u.Close()
	disposed := make(chan struct{})
	u.run(func(context.Context) (updateResult, error) {
		return updateResult{discard: func() { u.source.Cleanup(path); close(disposed) }}, nil
	})
	select {
	case <-disposed:
	case <-time.After(2 * time.Second):
		t.Fatal("host rejection leaked staged download")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("staged file survived")
	}
}
