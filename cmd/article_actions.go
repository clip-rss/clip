package main

import (
	"context"
	"net/url"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) reloadCounts() {
	v.bumpStateVersion()
	feeds, err := v.services.Business.Feeds.ListFeedsWithUnread()
	if err != nil {
		v.status = err.Error()
		return
	}
	v.unread = make(map[int64]int, len(feeds))
	v.totalUnread = 0
	for _, feed := range feeds {
		v.unread[feed.ID] = feed.UnreadCount
		v.totalUnread += feed.UnreadCount
	}
	if err := v.services.SyncBadge(context.Background()); err != nil {
		v.status = err.Error()
	}
}

func (v *runtimeView) syncArticleMetadata(id int64) {
	item, err := v.services.Business.Items.GetItem(id)
	if err != nil {
		v.status = err.Error()
		return
	}
	patch := func(target *store.Item) {
		target.IsRead, target.ReadAt, target.IsStarred = item.IsRead, item.ReadAt, item.IsStarred
	}
	for i := range v.items {
		if v.items[i].ID == id {
			patch(&v.items[i])
		}
	}
	if v.selected != nil && v.selected.ID == id {
		patch(v.selected)
	}
}

func (v *runtimeView) markArticle(id int64, read bool) {
	v.requests.CancelAutoRead()
	var err error
	if read {
		err = v.services.Business.Items.MarkRead(id)
	} else {
		err = v.services.Business.Items.MarkUnread(id)
	}
	if err != nil {
		v.status = err.Error()
		return
	}
	v.syncArticleMetadata(id)
	v.reloadCounts()
	v.requests.CancelSearch()
	v.loadItems(false)
}

func (v *runtimeView) toggleArticleStar(id int64) {
	if err := v.services.Business.Items.ToggleStar(id); err != nil {
		v.status = err.Error()
		return
	}
	v.syncArticleMetadata(id)
	v.requests.CancelSearch()
	v.loadItems(false)
}

func (v *runtimeView) markVisibleRead() {
	ids := make([]int64, 0, len(v.items))
	for _, item := range v.items {
		if !item.IsRead {
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	if err := v.services.Business.Items.BatchMarkRead(ids); err != nil {
		v.status = err.Error()
		return
	}
	now := time.Now()
	for i := range v.items {
		if !v.items[i].IsRead {
			v.items[i].IsRead, v.items[i].ReadAt = true, &now
		}
	}
	if v.selected != nil {
		v.syncArticleMetadata(v.selected.ID)
	}
	v.requests.CancelAutoRead()
	v.reloadCounts()
	v.requests.CancelSearch()
	v.loadItems(false)
}

func (v *runtimeView) starVisibleArticles() {
	for _, item := range v.items {
		if item.IsStarred {
			continue
		}
		if err := v.services.Business.Items.ToggleStar(item.ID); err != nil {
			v.status = err.Error()
			break
		}
		v.syncArticleMetadata(item.ID)
	}
	v.requests.CancelSearch()
	v.loadItems(false)
}

func (v *runtimeView) articleActions(c *ui.Context) {
	item := v.selected
	if item == nil {
		return
	}
	ui.Row(c).FillWidth().Wrap().Gap(4).Children(func() {
		readLabel := "reader.toolbar.markRead"
		if item.IsRead {
			readLabel = "reader.toolbar.markUnread"
		}
		shellButton(c, v.text(readLabel)).OnClick(func() { v.markArticle(item.ID, !item.IsRead) })
		starLabel := "reader.toolbar.star"
		if item.IsStarred {
			starLabel = "reader.toolbar.unstar"
		}
		shellButton(c, v.text(starLabel)).OnClick(func() { v.toggleArticleStar(item.ID) })
		parsed, err := url.Parse(item.URL)
		validURL := err == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https")
		shellButton(c, v.text("reader.toolbar.openInBrowser")).Disabled(!validURL).OnClick(func() {
			c.OpenURLThen(item.URL, func(err error) {
				if err != nil {
					v.status = err.Error()
				}
			})
		})
	})
}
