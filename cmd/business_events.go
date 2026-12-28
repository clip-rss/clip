package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/clip-rss/clip/api"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"

	"github.com/clip-rss/clip/internal/scheduler"
)

// businessReloadDelay coalesces bursts of refresh events (one per feed) into
// a single trailing state reload instead of reloading the list per event.
const businessReloadDelay = 300 * time.Millisecond

// businessSnapshot is the state loaded off the UI thread for a coalesced
// background reload.
type businessSnapshot struct {
	selectedID      int64
	feeds           []store.Feed
	categories      []store.Category
	unread          map[int64]int
	totalUnread     int
	selectedMissing bool
	err             error
	badgeErr        error
}

// Business events arrive through the window host, so all UI state stays on
// the UI thread. A list refresh leaves the selected object and loaded body intact.
func (v *runtimeView) reloadBusinessState() {
	v.bumpStateVersion()
	feeds, err := v.services.Business.Feeds.ListFeeds()
	if err != nil {
		v.status = err.Error()
		return
	}
	v.feeds = feeds
	v.categories, err = v.services.Business.Categories.ListCategories()
	if err != nil {
		v.status = err.Error()
		return
	}
	v.reloadCounts()
	if v.selected != nil {
		item, loadErr := v.services.Store.GetItem(v.selected.ID)
		if errors.Is(loadErr, store.ErrItemNotFound) {
			v.clearArticle()
		} else if loadErr != nil {
			v.status = loadErr.Error()
			return
		}
		if loadErr == nil && item == nil {
			v.clearArticle()
		}
	}
	if v.feedID != 0 {
		found := false
		for _, feed := range feeds {
			found = found || feed.ID == v.feedID
		}
		if !found {
			v.feedID = 0
		}
	}
	if v.requests != nil {
		v.loadItems(false)
	}
}

// scheduleBusinessReload debounces refresh-driven reloads and runs the
// database work off the UI thread so a burst of feed events cannot freeze it.
func (v *runtimeView) scheduleBusinessReload() {
	if v.requests == nil || v.services == nil {
		v.reloadBusinessState()
		return
	}
	selectedID := int64(0)
	if v.selected != nil {
		selectedID = v.selected.ID
	}
	v.reloadMu.Lock()
	v.reloadSelectedID = selectedID
	v.reloadGeneration++
	generation := v.reloadGeneration
	if v.reloadTimer != nil {
		v.reloadTimer.Stop()
	}
	v.reloadTimer = time.AfterFunc(businessReloadDelay, func() {
		v.startBusinessReload(generation)
	})
	v.reloadMu.Unlock()
}

func (v *runtimeView) startBusinessReload(generation uint64) {
	v.reloadMu.Lock()
	if generation != v.reloadGeneration {
		v.reloadMu.Unlock()
		return
	}
	selectedID := v.reloadSelectedID
	version := v.stateVersion
	v.reloadTimer = nil
	v.reloadMu.Unlock()
	requests, services := v.requests, v.services
	if requests == nil || services == nil {
		return
	}
	requests.Background(func(ctx context.Context) func() {
		snapshot := loadBusinessSnapshot(ctx, services, selectedID)
		return func() {
			v.reloadMu.Lock()
			stale := version != v.stateVersion
			v.reloadMu.Unlock()
			if stale {
				v.scheduleBusinessReload()
				return
			}
			v.applyBusinessSnapshot(snapshot)
		}
	})
}

// bumpStateVersion invalidates in-flight background snapshots after a
// synchronous state change so an older load cannot overwrite newer UI state.
func (v *runtimeView) bumpStateVersion() {
	v.reloadMu.Lock()
	v.stateVersion++
	v.reloadMu.Unlock()
}

func loadBusinessSnapshot(ctx context.Context, services *clipruntime.Services, selectedID int64) businessSnapshot {
	snapshot := businessSnapshot{selectedID: selectedID}
	feeds, err := services.Business.Feeds.ListFeeds()
	if err != nil {
		snapshot.err = err
		return snapshot
	}
	snapshot.feeds = feeds
	categories, err := services.Business.Categories.ListCategories()
	if err != nil {
		snapshot.err = err
		return snapshot
	}
	snapshot.categories = categories
	unreadFeeds, err := services.Business.Feeds.ListFeedsWithUnread()
	if err != nil {
		snapshot.err = err
		return snapshot
	}
	snapshot.unread = make(map[int64]int, len(unreadFeeds))
	for _, feed := range unreadFeeds {
		snapshot.unread[feed.ID] = feed.UnreadCount
		snapshot.totalUnread += feed.UnreadCount
	}
	if selectedID != 0 {
		item, loadErr := services.Store.GetItem(selectedID)
		if errors.Is(loadErr, store.ErrItemNotFound) || (loadErr == nil && item == nil) {
			snapshot.selectedMissing = true
		} else if loadErr != nil {
			snapshot.err = loadErr
			return snapshot
		}
	}
	if err := services.SyncBadge(ctx); err != nil {
		snapshot.badgeErr = err
	}
	return snapshot
}

func (v *runtimeView) applyBusinessSnapshot(snapshot businessSnapshot) {
	if snapshot.err != nil {
		v.status = snapshot.err.Error()
		return
	}
	v.feeds = snapshot.feeds
	v.categories = snapshot.categories
	v.unread = snapshot.unread
	v.totalUnread = snapshot.totalUnread
	if snapshot.badgeErr != nil {
		v.status = snapshot.badgeErr.Error()
	}
	if v.selected != nil && v.selected.ID == snapshot.selectedID && snapshot.selectedMissing {
		v.clearArticle()
	}
	if v.feedID != 0 {
		found := false
		for _, feed := range snapshot.feeds {
			found = found || feed.ID == v.feedID
		}
		if !found {
			v.feedID = 0
		}
	}
	if v.requests != nil {
		v.loadItems(false)
	}
}

func (v *runtimeView) businessEvent(name string, payload any) {
	data, _ := payload.(map[string]any)
	id, _ := data["feedId"].(int64)
	if v.refreshingFeeds == nil {
		v.refreshingFeeds = map[int64]bool{}
	}
	switch name {
	case api.FontDownloadProgressEvent:
		if id, _ := data["id"].(string); v.fontLoading && id == v.fontDownloadID {
			v.fontDownloaded, _ = data["downloaded"].(int64)
			v.fontDownloadTotal, _ = data["total"].(int64)
		}
	case api.DatabaseRestoreProgressEvent:
		if v.settingsPage.busy {
			percent, _ := data["percent"].(int)
			v.settingsPage.progress = float64(percent) / 100
			v.settingsPage.progressLabel = v.text("settings.data.restoreProgress")
		}
	case scheduler.FeedRefreshFinishedEvent:
		delete(v.refreshingFeeds, id)
	case scheduler.FeedRefreshingEvent:
		v.refreshingFeeds[id] = true
	case scheduler.ItemsUpdatedEvent:
		delete(v.refreshingFeeds, id)
		v.scheduleBusinessReload()
	case scheduler.FeedErrorEvent:
		delete(v.refreshingFeeds, id)
		if data, ok := payload.(map[string]any); ok {
			if err, ok := data["error"]; ok {
				v.status = fmt.Sprint(err)
			}
		}
		v.scheduleBusinessReload()
	}
}
