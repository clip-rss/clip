package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/clip-rss/clip/internal/lifetime"
	"github.com/clip-rss/clip/internal/logging"
	"github.com/clip-rss/clip/internal/nativeupdate"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

type nativeUpdateController struct {
	view                         *runtimeView
	source                       *nativeupdate.Service
	ctx                          context.Context
	cancel                       context.CancelFunc
	host                         clipruntime.Host
	gate                         clipruntime.RequestController
	work                         lifetime.Group
	show, close, quit            func()
	state, errorKey, errorDetail string
	busy                         bool
	manualCheck                  bool
	updateAvailable              bool
	noUpdate                     atomic.Bool
	release                      *nativeupdate.Release
	notesOptions                 *markdown.Options
	staged                       string
	restartArgs                  []string
	externalLaunched             bool
	pendingMu                    sync.Mutex
	pending                      map[uint64]func()
	progress                     *updateProgress
	openInstaller                func(string) error
}

type updateProgress struct{ downloaded, total atomic.Int64 }

type updateResult struct{ apply, discard func() }

// newNativeUpdates takes the arguments that restart the freshly installed
// application. Production packages must not replay -data-dir: the isolation
// guard rejects the shared directory on a cold start, so only isolated
// profiles pass their directory here.
func newNativeUpdates(parent context.Context, view *runtimeView, source *nativeupdate.Service, host clipruntime.Host, restartArgs []string) *nativeUpdateController {
	ctx, cancel := context.WithCancel(parent)
	return &nativeUpdateController{ctx: ctx, cancel: cancel, view: view, source: source, host: host, restartArgs: restartArgs, state: "updater.checking", quit: mygo.App.Quit, openInstaller: mygo.Shell.OpenPath}
}

func (u *nativeUpdateController) Check() {
	if u.ctx.Err() != nil {
		return
	}
	if u.busy && u.state == "updater.checking" {
		u.manualCheck = true
		return
	}
	if u.busy || u.staged != "" {
		if u.show != nil {
			u.show()
		}
		return
	}
	u.check(true)
}
func (u *nativeUpdateController) CheckSilent() {
	if !u.busy && u.staged == "" {
		u.check(false)
	}
}
func (u *nativeUpdateController) ConfirmedNoUpdate() bool { return u.noUpdate.Load() }

func (u *nativeUpdateController) check(manual bool) {
	if u.busy || u.ctx.Err() != nil {
		return
	}
	logging.Printf("update", "checking release")
	if !u.externalLaunched {
		u.source.Cleanup(u.staged)
	}
	u.staged, u.release, u.state = "", nil, "updater.checking"
	u.notesOptions, u.manualCheck = nil, manual
	u.noUpdate.Store(false)
	u.externalLaunched = false
	u.run(func(ctx context.Context) (updateResult, error) {
		release, err := u.source.Check(ctx)
		return updateResult{apply: func() { u.finishCheck(release, err) }}, nil
	})
}

func (u *nativeUpdateController) finishCheck(release *nativeupdate.Release, err error) {
	manual := u.manualCheck
	u.manualCheck = false
	if err != nil {
		u.fail(err)
		if manual {
			u.showCheckMessage(mygo.MessageError, u.errorKey, u.errorDetail)
		}
		return
	}
	u.release = release
	u.updateAvailable = release != nil
	u.noUpdate.Store(release == nil)
	if release == nil {
		u.state = "updater.upToDate"
		if manual {
			u.showCheckMessage(mygo.MessageInfo, u.state, "")
		}
		return
	}
	u.state = "updater.updateAvailable"
	if manual && u.show != nil {
		u.show()
	}
}

func (u *nativeUpdateController) showCheckMessage(kind mygo.MessageType, key, detail string) {
	if u.view == nil || u.view.showSettingsMessage == nil {
		return
	}
	_, err := u.view.showSettingsMessage(mygo.MessageOptions{
		Type: kind, Title: u.view.text("native.updateTitle"), Message: u.view.text(key), Detail: detail,
	})
	if err != nil {
		logging.Warnf("update", "could not show check result: %v", err)
	}
}

func (u *nativeUpdateController) run(load func(context.Context) (updateResult, error)) {
	if u.busy || u.ctx.Err() != nil {
		return
	}
	u.busy, u.errorKey, u.errorDetail = true, "", ""
	request, version := u.gate.Begin(u.ctx)
	ctx, done, err := u.work.Begin(request)
	if err != nil {
		u.busy = false
		return
	}
	go func() {
		defer done()
		result, err := load(ctx)
		var once sync.Once
		discard := func() {
			once.Do(func() {
				if result.discard != nil {
					result.discard()
				}
			})
		}
		u.pendingMu.Lock()
		if u.pending == nil {
			u.pending = make(map[uint64]func())
		}
		if ctx.Err() == nil {
			u.pending[version] = discard
		}
		u.pendingMu.Unlock()
		if ctx.Err() != nil {
			discard()
			return
		}
		if hostErr := u.host.Update(u.ctx, func() {
			u.pendingMu.Lock()
			delete(u.pending, version)
			u.pendingMu.Unlock()
			if u.ctx.Err() != nil || request.Err() != nil || version != u.gate.Current() {
				discard()
				return
			}
			u.busy = false
			if err != nil {
				discard()
				u.fail(err)
				return
			}
			if result.apply != nil {
				result.apply()
			}
		}); hostErr != nil {
			u.pendingMu.Lock()
			delete(u.pending, version)
			u.pendingMu.Unlock()
			discard()
		}
	}()
}

func (u *nativeUpdateController) fail(err error) {
	u.noUpdate.Store(false)
	u.state, u.errorKey = "updater.updateFailed", updateErrorKey(err)
	u.errorDetail = err.Error()
	logging.Warnf("update", "operation failed: %s", u.errorKey)
}

func updateErrorKey(err error) string {
	switch {
	case errors.Is(err, nativeupdate.ErrChecksum):
		return "updater.errors.checksumMismatch"
	case errors.Is(err, nativeupdate.ErrAsset):
		return "updater.errors.noAssets"
	case errors.Is(err, os.ErrPermission):
		return "updater.errors.permissionDenied"
	case errors.Is(err, context.DeadlineExceeded):
		return "updater.errors.timeout"
	default:
		return "updater.errorOccurred"
	}
}

func (u *nativeUpdateController) download() {
	if u.release == nil || u.busy {
		return
	}
	release := u.release
	logging.Printf("update", "download started")
	u.state = "updater.downloading"
	progress := &updateProgress{}
	u.progress = progress
	u.run(func(ctx context.Context) (updateResult, error) {
		prepared, err := u.source.PrepareDownload(ctx, release)
		if err != nil {
			return updateResult{}, err
		}
		var last time.Time
		staged, err := u.source.Download(ctx, prepared, func(done, total int64) {
			progress.downloaded.Store(done)
			progress.total.Store(total)
			if time.Since(last) >= 100*time.Millisecond {
				last = time.Now()
				_ = u.host.Update(u.ctx, func() {})
			}
		})
		return updateResult{apply: func() {
			u.release, u.staged, u.state = prepared, staged, "updater.updateReady"
		}, discard: func() { u.source.Cleanup(staged) }}, err
	})
}

func (u *nativeUpdateController) install() {
	if u.staged == "" || u.busy || u.release == nil {
		return
	}
	logging.Printf("update", "installation requested")
	if err := u.view.flushNote(); err != nil {
		u.state, u.errorKey, u.errorDetail = "updater.updateFailed", "updater.errorOccurred", err.Error()
		return
	}
	if externalInstaller(u.release.Asset.Name) {
		path, checksum := u.staged, u.release.SHA256
		u.state = "updater.verifying"
		u.run(func(ctx context.Context) (updateResult, error) {
			if err := nativeupdate.Verify(ctx, path, checksum); err != nil {
				return updateResult{}, err
			}
			return updateResult{apply: func() {
				if err := u.openInstaller(path); err != nil {
					u.state, u.errorKey, u.errorDetail = "updater.updateFailed", updateErrorKey(err), err.Error()
				} else {
					u.externalLaunched = true
					u.state = "updater.updateReady"
				}
			}}, nil
		})
		return
	}
	archive, release := u.staged, u.release
	u.state = "updater.installing"
	u.run(func(ctx context.Context) (updateResult, error) {
		exe, err := os.Executable()
		if err != nil {
			return updateResult{}, err
		}
		plan, err := nativeupdate.PrepareInstall(archive, release, exe, u.restartArgs)
		if err == nil {
			err = nativeupdate.PrepareHelper(plan, exe)
		}
		if ctx.Err() != nil || err != nil {
			if plan.Validate() == nil {
				_ = os.RemoveAll(plan.Stage)
			}
			if err == nil {
				err = ctx.Err()
			}
			return updateResult{}, err
		}
		return updateResult{discard: func() { _ = os.RemoveAll(plan.Stage) }, apply: func() {
			if err := u.view.flushNote(); err != nil {
				_ = os.RemoveAll(plan.Stage)
				u.state, u.errorKey, u.errorDetail = "updater.updateFailed", "updater.errorOccurred", err.Error()
				return
			}
			if err := nativeupdate.LaunchHelper(plan, exe); err != nil {
				_ = os.RemoveAll(plan.Stage)
				u.state, u.errorKey, u.errorDetail = "updater.updateFailed", updateErrorKey(err), err.Error()
				return
			}
			u.quit()
		}}, nil
	})
}

// updateRestartArgs returns the arguments that relaunch the freshly installed
// build. A production package already uses the shared data directory, and
// replaying it as -data-dir fails the cold-start isolation guard.
func updateRestartArgs(root string, isolated bool) []string {
	if !isolated {
		return nil
	}
	return []string{"-data-dir", root}
}

func externalInstaller(name string) bool {
	name = strings.ToLower(name)
	return strings.HasSuffix(name, ".dmg") || strings.HasSuffix(name, ".pkg") || strings.HasSuffix(name, ".exe") && (strings.Contains(name, "installer") || strings.Contains(name, "setup"))
}

func (u *nativeUpdateController) cancelOperation() {
	u.gate.Cancel()
	u.discardPending()
	u.busy, u.manualCheck = false, false
	if u.staged != "" {
		u.state = "updater.updateReady"
	} else if u.release != nil {
		u.state = "updater.updateAvailable"
	} else {
		u.state = "native.settingsCanceled"
	}
}
func (u *nativeUpdateController) discardPending() {
	u.pendingMu.Lock()
	defer u.pendingMu.Unlock()
	for version, dispose := range u.pending {
		dispose()
		delete(u.pending, version)
	}
}

func (u *nativeUpdateController) Close() {
	u.cancel()
	u.gate.Cancel()
	u.work.Stop()
	u.discardPending()
	if !u.externalLaunched {
		u.source.Cleanup(u.staged)
	}
}

func (u *nativeUpdateController) render(c *ui.Context) {
	ui.Column(c).Fill().MinHeight(0).Padding(20, 24).Gap(12).Children(func() {
		u.renderStatus(c)
		if u.release != nil {
			u.renderRelease(c)
		} else {
			ui.Box(c).Grow(1).MinHeight(0)
		}
		u.renderActions(c)
	})
}

func (u *nativeUpdateController) renderStatus(c *ui.Context) {
	v := u.view
	ui.Text(c, v.text(u.state)).FontSize(20).Bold().Role(ui.RoleStatus)
	if u.errorKey != "" {
		ui.Text(c, v.text(u.errorKey)).Wrap().TextColor(c.Theme().Danger).Role(ui.RoleAlert)
		ui.Text(c, u.errorDetail).Wrap().MaxLines(3).Selectable().Tooltip(u.errorDetail)
	}
	if u.state == "updater.downloading" {
		done, total := u.progress.downloaded.Load(), u.progress.total.Load()
		if total > 0 {
			percent := min(100, int(float64(done)/float64(total)*100))
			ui.Progress(c, float64(percent)/100).FillWidth()
			ui.Text(c, feedbackMessage{key: "updater.downloadProgress", parameters: map[string]string{"pct": strconv.Itoa(percent), "written": fmt.Sprintf("%.1f MiB", float64(done)/(1024*1024)), "total": fmt.Sprintf("%.1f MiB", float64(total)/(1024*1024))}}.text(v.settings.Language)).Wrap()
		} else {
			ui.Text(c, v.text("updater.startingDownload"))
		}
	}
}

func (u *nativeUpdateController) renderRelease(c *ui.Context) {
	v, release := u.view, u.release
	date := "—"
	if !release.PublishedAt.IsZero() {
		date = release.PublishedAt.UTC().Format(time.DateOnly)
	}
	ui.Row(c).FillWidth().Wrap().Gap(14).Children(func() {
		for _, field := range []struct{ label, value string }{
			{"updater.currentVersion", u.source.CurrentVersion},
			{"updater.latestVersion", release.Version},
			{"updater.publishedAt", date},
		} {
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Text(c, v.text(field.label)).TextColor(c.Theme().TextMuted).Wrap()
				ui.Text(c, field.value).FontWeight(600).Wrap().Selectable()
			})
		}
	})
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(c.Theme().Border)
	ui.Text(c, v.text("updater.releaseNotes")).FontWeight(600)
	ui.Scroll(c.Key("release-notes")).FillWidth().Grow(1).MinHeight(0).Label(v.text("updater.releaseNotes")).Children(func() {
		ui.Column(c).FillWidth().Padding(0, 12, 0, 0).Children(func() {
			if strings.TrimSpace(release.Notes) == "" {
				ui.Text(c, v.text("updater.noReleaseNotes")).TextColor(c.Theme().TextMuted).Wrap()
				return
			}
			renderAboutMarkdown(c, release.Notes, u.releaseURL(), &u.notesOptions, func(url string) { u.openURL(c, url) })
		})
	})
}

func (u *nativeUpdateController) renderActions(c *ui.Context) {
	v := u.view
	ui.Row(c).FillWidth().Shrink(0).Wrap().Gap(8).Justify(ui.End).Children(func() {
		v.shellGlassButton(c, v.text("updater.later")).OnClick(func() {
			if u.close != nil {
				u.close()
			}
		})
		if u.busy {
			v.shellGlassButton(c, v.text("native.cancel")).OnClick(u.cancelOperation)
		}
		v.shellGlassButton(c, v.text("updater.githubReleases")).OnClick(func() { u.openURL(c, u.releaseURL()) })
		if u.release != nil && u.staged == "" {
			v.shellGlassPrimaryButton(c, v.text("native.downloadUpdate")).Disabled(u.busy).OnClick(u.download)
		}
		if u.staged != "" {
			label := v.text("updater.restartApply")
			if externalInstaller(u.release.Asset.Name) {
				label = v.text("native.openInstaller")
			}
			v.shellGlassPrimaryButton(c, label).Disabled(u.busy).OnClick(u.install)
		}
	})
}

func (u *nativeUpdateController) releaseURL() string {
	const releases = "https://github.com/clip-rss/clip/releases/"
	if u.release != nil && strings.HasPrefix(u.release.URL, releases) {
		return u.release.URL
	}
	return releases + "latest"
}

func (u *nativeUpdateController) openURL(c *ui.Context, url string) {
	c.OpenURLThen(url, func(err error) {
		if err != nil {
			u.errorKey, u.errorDetail = "updater.errorOccurred", err.Error()
		}
	})
}
