package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"runtime"

	"log"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/download"
	"github.com/clip-rss/clip/internal/logging"
	"github.com/clip-rss/clip/internal/nativeactivation"
	"github.com/clip-rss/clip/internal/nativeupdate"
	"github.com/clip-rss/clip/internal/notify"
	"github.com/clip-rss/clip/internal/readermedia"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/scheduler"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	if handled, err := nativeupdate.HandleHelper(os.Args); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() (result error) {
	check := flag.Bool("check", false, "validate native runtime")
	dataDir := flag.String("data-dir", "", "isolated data directory (optional for production builds, required otherwise)")
	notificationURL := flag.String("notification-url", "", "native notification activation URL")
	reviewOrigin := flag.String("review-origin", "", "optional loopback desktop review fixtures")
	reviewNotificationID := flag.Int64("review-notification-id", 0, "send one isolated review article notification")
	smoke := flag.Bool("smoke", false, "exit after rendering the native runtime window")
	smokeRefresh := flag.Bool("smoke-refresh", false, "refresh the isolated profile and exit after applying the result to the native window")
	smokeChildren := flag.Bool("smoke-children", false, "open both native child windows and exit after rendering them")
	flag.Parse()
	*dataDir = nativeDevDataDirectory(*dataDir)
	paths, err := clipruntime.ResolvePaths()
	if err != nil {
		return err
	}
	if *check {
		fmt.Printf("clip runtime ready: %s\n", paths.Root)
		return nil
	}
	if *dataDir == "" {
		// Production packages open the shared Clip data directory, exactly as the
		// legacy entry did, so an upgrade keeps subscriptions, articles, settings,
		// credentials, and fonts in place. Everything else keeps the migration
		// guard and must name an isolated copy.
		if !productionDataDirectoryAllowed {
			return fmt.Errorf("-data-dir is required: use an isolated data copy during migration")
		}
	} else {
		paths, err = clipruntime.IsolatedPaths(*dataDir, paths)
		if err != nil {
			return err
		}
	}
	if err := logging.InitAt(paths.Logs); err != nil {
		log.Printf("initialize logging: %v", err)
	}
	defer func() {
		if err := logging.Close(); result == nil {
			result = err
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	activation, forwarded, err := nativeactivation.Open(ctx, paths.Root, *notificationURL)
	if err != nil {
		return err
	}
	if forwarded {
		return nil
	}
	defer activation.Close()
	// A finished update intentionally leaves its staging directory next to the
	// application: the helper runs from it until the new build starts. Remove
	// it here, retrying briefly while that helper finishes exiting.
	if executable, err := os.Executable(); err == nil {
		go func() {
			for attempt := 0; attempt < 120; attempt++ {
				if nativeupdate.CleanupStages(executable) {
					return
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(500 * time.Millisecond):
				}
			}
		}()
	}
	platform := &nativePlatform{ctx: ctx}
	if err := platform.initializeNotifications(paths.Root, *dataDir != ""); err != nil {
		log.Printf("notification registration: %v", err)
		platform.send = func(context.Context, mygo.NotificationOptions) error { return err }
	}
	version := mygo.App.Version()
	if version == "" {
		// mygo build injects mygo.json's version through ldflags. A plain
		// `go build` has no release version and must not masquerade as one.
		version = "0.0.0-dev"
	}
	services, err := clipruntime.OpenServicesWithOptions(paths, clipruntime.ServiceOptions{Platforms: platform.platforms(), NotificationSender: platform, Badge: platform, Version: version, ChangelogURL: "https://raw.githubusercontent.com/clip-rss/clip/main/CHANGELOG.md"})
	if err != nil {
		return err
	}
	defer func() {
		if err := services.Close(context.Background()); result == nil {
			result = err
		}
	}()
	platform.emit = services.Events.Emit
	if *reviewNotificationID < 0 || *reviewNotificationID > 0 && *reviewOrigin == "" {
		return fmt.Errorf("review notifications require a loopback review origin")
	}
	updateEndpoint := "https://api.github.com/repos/clip-rss/clip/releases/latest"
	if *reviewOrigin != "" {
		u, err := url.Parse(*reviewOrigin)
		if err != nil || u.Scheme != "http" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !(u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()) {
			return fmt.Errorf("review origin must be a loopback HTTP origin")
		}
		updateEndpoint = *reviewOrigin + "/updates/latest"
		api.ConfigureFontSources(services.Business.Fonts, *reviewOrigin+"/fonts/catalog", *reviewOrigin+"/fonts/")
	}
	defer cancel()
	view, err := newRuntimeView(services)
	if err != nil {
		return err
	}
	view.mediaRelay, err = readermedia.New(services.Fetcher.Client())
	if err != nil {
		return err
	}
	view.fontDirectory = paths.Fonts
	updateClient := download.NewClient(services.DownloadProxy)
	defer updateClient.CloseIdleConnections()
	view.reloadReaderFonts()
	defer func() {
		if view.media != nil {
			view.media.close()
			view.media = nil
		}
		view.mediaRelay.Close()
		if view.favicons != nil {
			view.favicons.close()
		}
		if err := view.flushNote(); result == nil {
			result = err
		}
		if view.requests != nil {
			view.requests.Close()
		}
	}()
	var built atomic.Bool
	var refreshed atomic.Bool
	var refreshFailed atomic.Bool
	var first sync.Once
	var requests sync.WaitGroup
	var notificationWindow *mygo.Window
	offNotification := mygo.App.OnNotificationClick(func(id string) {
		if ctx.Err() != nil {
			return
		}
		articleID, valid := notificationArticleID(id)
		if !valid {
			return
		}
		if notificationWindow != nil {
			notificationWindow.Restore()
			notificationWindow.Show()
			notificationWindow.Focus()
		}
		view.locateNotification(articleID)
	})
	defer offNotification()
	offNetwork := mygo.Network.OnChanged(func(status mygo.NetworkStatus) {
		if ctx.Err() == nil {
			services.Scheduler.SetOfflineMode(!status.Online)
		}
	})
	defer offNetwork()
	mygo.App.WhenReady(func() {
		services.Scheduler.SetOfflineMode(!mygo.Network.Status().Online)
		var window *mygo.Window
		runRefresh := func(fetch func() ([]scheduler.RefreshResult, error)) {
			if view.refreshing || ctx.Err() != nil {
				return
			}
			view.refreshing = true
			requests.Add(1)
			go func() {
				defer requests.Done()
				results, err := fetch()
				failed := err != nil
				for _, result := range results {
					failed = failed || result.Err != nil
				}
				window.Update(func() {
					if ctx.Err() != nil {
						return
					}
					view.refreshing = false
					for _, result := range results {
						delete(view.refreshingFeeds, result.FeedID)
					}
					view.showMessage("native.refreshed", map[string]string{"count": strconv.Itoa(len(results))})
					if err != nil {
						view.status = err.Error()
					}
					for _, result := range results {
						if result.Err != nil {
							view.status += "\n" + result.Err.Error()
						}
					}
					view.reloadBusinessState()
					if *smokeRefresh {
						refreshFailed.Store(failed)
						refreshed.Store(true)
						log.Printf("native refresh applied: feeds=%d failed=%t", len(results), failed)
						time.AfterFunc(time.Second, func() { mygo.App.Quit() })
					}
				})
			}()
		}
		refreshFeed := func(id int64) ([]scheduler.RefreshResult, error) {
			result, err := services.API().RefreshFeed(ctx, id)
			return []scheduler.RefreshResult{result}, err
		}
		refresh := func() {
			if view.feedID != 0 {
				runRefresh(func() ([]scheduler.RefreshResult, error) { return refreshFeed(view.feedID) })
				return
			}
			runRefresh(func() ([]scheduler.RefreshResult, error) { return services.API().RefreshAll(ctx) })
		}
		view.refreshCurrent = refresh
		view.forceRefresh = func() {
			runRefresh(func() ([]scheduler.RefreshResult, error) { return services.API().ForceRefreshAll(ctx) })
		}
		view.refreshOne = func(id int64) {
			runRefresh(func() ([]scheduler.RefreshResult, error) { return refreshFeed(id) })
		}
		// Refreshing a folder walks its feeds sequentially under the same
		// global refresh guard as the other refresh actions.
		view.refreshFeeds = func(ids []int64) {
			runRefresh(func() ([]scheduler.RefreshResult, error) {
				results := make([]scheduler.RefreshResult, 0, len(ids))
				for _, id := range ids {
					if ctx.Err() != nil {
						return results, ctx.Err()
					}
					feedResults, err := refreshFeed(id)
					results = append(results, feedResults...)
					if err != nil {
						return results, err
					}
				}
				return results, nil
			})
		}
		// Apply persisted appearance before creating the native window so its
		// title bar and initial background agree on the very first frame.
		view.configureAppearance()
		initialTheme := view.shellTheme(view.settings.Theme, mygo.Theme.IsDark())
		width, height := view.state.WindowSize()
		window = mygo.NewWindow(mygo.WindowOptions{Title: "Clip", Width: width, Height: height, MinWidth: 800, MinHeight: 600,
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			TitleBarHeight:  int(shellToolbarHeight),
			Vibrancy:        mygo.VibrancySidebar,
			BackgroundColor: colorHex(initialTheme.Background),
			Content: ui.View(func(c *ui.Context) {
				theme := view.shellTheme(view.settings.Theme, mygo.Theme.IsDark())
				view.applyWindowPreferences(c, &theme)
				if c.Vibrancy() {
					c.Root().Background(ui.Transparent)
				}
				first.Do(func() {
					built.Store(true)
					log.Print("native runtime view built")
					if *smoke && !*smokeRefresh {
						time.AfterFunc(time.Second, func() { mygo.App.Quit() })
					}
				})
				view.shell(c, refresh)
			}),
		})
		children := &childWindows{parent: window, view: view}
		view.showSettingsWindow, view.showFontWindow = children.showSettings, children.showFonts
		view.showFontPreviewWindow = children.showFontPreview
		view.showSettingsMessage = children.settingsMessage
		view.showRemoteOPMLWindow, view.closeRemoteOPMLWindow = children.showRemoteOPML, children.closeRemoteOPML
		view.appearanceChanged = func() {
			view.applyAppearance(window)
			window.Update(func() {})
			children.refresh()
			mygo.App.SetMenu(nativeApplicationMenu(view, children))
		}
		view.favicons = newFaviconCache(ctx, services.Fetcher.Client(), window.Update)
		view.applyAppearance(window)
		if *smoke || *smokeRefresh {
			actualWidth, actualHeight := window.Size()
			log.Printf("native window size: %dx%d", actualWidth, actualHeight)
		}
		offTheme := mygo.Theme.OnUpdated(func() {
			window.Update(func() {
				theme := view.shellTheme(view.settings.Theme, mygo.Theme.IsDark())
				_ = window.SetBackgroundColor(colorHex(theme.Background))
				children.refresh()
			})
		})
		window.OnResize(func() {
			width, height := window.Size()
			if width < 800 || height < 600 {
				return
			}
			view.state.WindowWidth, view.state.WindowHeight = width, height
			if err := services.SaveUIState(view.state); err != nil {
				view.status = err.Error()
			}
		})
		platform.window = window
		window.OnClose(func(e *mygo.CloseEvent) {
			if err := view.flushNote(); err != nil {
				e.PreventDefault()
				window.Update(func() {})
			}
		})
		window.OnClosed(func() {
			if view.media != nil {
				view.media.close()
				view.media = nil
			}
		})
		notificationWindow = window
		view.importSource = platform.openOPML
		host := clipruntime.HostFuncs{UpdateFn: func(ctx context.Context, fn func()) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			window.Update(func() { fn(); children.refresh() })
			return nil
		}}
		view.requests = clipruntime.NewReaderRequests(ctx, services, host)
		requests.Add(1)
		go func() {
			defer requests.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case id := <-activation.Clicks:
					_ = host.Update(ctx, func() {
						if ctx.Err() != nil {
							return
						}
						window.Restore()
						window.Show()
						window.Focus()
						if id > 0 {
							view.locateNotification(id)
						}
					})
				}
			}
		}()
		restartArgs := updateRestartArgs(paths.Root, *dataDir != "")
		view.updater = newNativeUpdates(ctx, view, &nativeupdate.Service{Client: updateClient,
			Endpoint: updateEndpoint, CurrentVersion: services.Business.System.Version(),
			Platform: runtime.GOOS, Arch: runtime.GOARCH, Directory: filepath.Join(paths.Root, "updates")}, host, restartArgs)
		view.updater.show = children.showUpdates
		view.updater.close = children.closeUpdates
		if *reviewOrigin != "" {
			view.updater.restartArgs = append(view.updater.restartArgs, "-review-origin", *reviewOrigin)
		}
		api.ConfigureSystemUpdates(services.Business.System, view.updater)
		mygo.App.SetMenu(nativeApplicationMenu(view, children))
		view.saveReaderImage = func(raw, base string) {
			key, articleID := view.lightboxKey, view.selected.ID
			view.requests.SaveReaderImage(raw, base, func(err error) {
				if err != nil {
					view.status = err.Error()
					if view.selected != nil && view.selected.ID == articleID && view.media != nil {
						if entry := view.media.entries[key]; entry != nil {
							entry.err = err.Error()
						}
					}
				}
			})
		}
		view.search()
		if view.pendingArticle != 0 {
			view.locateNotification(view.pendingArticle)
		}
		unsubscribe := services.Events.Subscribe(ctx, host, func(name string, payload any) {
			view.businessEvent(name, payload)
			if err := services.SyncBadge(ctx); err != nil {
				log.Printf("badge: %v", err)
			}
		})
		if err := services.SyncBadge(ctx); err != nil {
			log.Printf("badge: %v", err)
		}
		mygo.App.OnWillQuit(func(e *mygo.QuitEvent) {
			if err := view.flushNote(); err != nil {
				e.PreventDefault()
				window.Update(func() {})
				return
			}
			if view.media != nil {
				view.media.close()
				view.media = nil
			}
			cancel()
			children.close()
			unsubscribe()
			offNotification()
			offNetwork()
			offTheme()
		})
		if err := services.Start(ctx); err != nil {
			view.status = err.Error()
		} else if *smokeRefresh {
			refresh()
		}
		log.Print("native shell ready")
		if *reviewNotificationID > 0 {
			requests.Add(1)
			go func() {
				defer requests.Done()
				item, err := services.Business.Items.GetItem(*reviewNotificationID)
				if err == nil && item != nil {
					err = platform.Send(notify.Message{ID: fmt.Sprintf("article:%d", item.ID), Title: "Clip", Body: item.Title})
				}
				if err != nil {
					log.Printf("review notification: %v", err)
				} else {
					log.Print("review notification submitted")
				}
			}()
		}
		if !*smoke && !*smokeRefresh && !*smokeChildren {
			view.updater.CheckSilent()
		}
		if *smokeChildren {
			children.showSettings()
			children.showFonts()
			children.showSettings()
			children.showFonts()
			time.AfterFunc(5*time.Second, func() { mygo.App.Quit() })
		}
	})
	if *smoke || *smokeRefresh || *smokeChildren {
		time.AfterFunc(15*time.Second, func() { mygo.App.Quit() })
	}
	runErr := mygo.App.Run()
	cancel()
	if view.updater != nil {
		view.updater.Close()
	}
	requests.Wait()
	if runErr != nil {
		return runErr
	}
	if (*smoke || *smokeRefresh || *smokeChildren) && !built.Load() {
		return fmt.Errorf("native window smoke failed: no view was built")
	}
	if *smokeRefresh && (!refreshed.Load() || refreshFailed.Load()) {
		return fmt.Errorf("native refresh smoke failed: completed=%t failed=%t", refreshed.Load(), refreshFailed.Load())
	}
	return nil
}
