package main

import (
	"errors"
	"fmt"
	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/store"

	"github.com/clip-rss/clip/internal/scheduler"
)

// Business events arrive through the window host, so all UI state stays on
// the UI thread. A list refresh leaves the selected object and loaded body intact.
func (v *runtimeView) reloadBusinessState() {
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
		v.reloadBusinessState()
	case scheduler.FeedErrorEvent:
		delete(v.refreshingFeeds, id)
		if data, ok := payload.(map[string]any); ok {
			if err, ok := data["error"]; ok {
				v.status = fmt.Sprint(err)
			}
		}
		v.reloadBusinessState()
	}
}
