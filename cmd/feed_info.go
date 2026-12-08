package main

import (
	"net/url"
	"strconv"
	"time"

	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) feedInfoDialog(c *ui.Context) {
	e := &v.treeEdit
	shellModalLayout(c.Key("feed-info-dialog"), &e.open, 0, func() {
		width, height := c.Size()
		ui.Column(c).Width(min(480, width-40)).Children(func() {
			ui.Row(c).FillWidth().Height(56).Padding(0, 24).Children(func() {
				ui.Text(c, v.text("feed.info.title")).FontSize(18).Bold().Grow(1)
				articleIconButton(c, clearIcon).Label(v.text("native.cancel") + " · " + v.text("feed.info.title")).OnClick(func() { e.open = false })
			})
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
			ui.Scroll(c.Key("feed-info-body")).FillWidth().MaxHeight(max(100, min(height-180, height*0.85-122))).Children(func() {
				ui.Column(c).FillWidth().Padding(20, 24).Children(func() {
					for _, feed := range v.feeds {
						if feed.ID == e.id {
							v.feedInfoContent(c, feed)
						}
					}
					if e.failure != "" {
						ui.Text(c, e.failure).Wrap().Role(ui.RoleAlert).TextColor(c.Theme().Danger)
					}
				})
			})
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
			ui.Row(c).FillWidth().Height(64).Padding(0, 24).Children(func() {
				ui.Box(c).Grow(1)
				v.shellGlassButton(c, v.text("confirm.confirm")).Label(v.text("reader.lightbox.close")).Height(40).OnClick(func() { e.open = false })
			})
		})
	})
}

func (v *runtimeView) feedInfoContent(c *ui.Context, feed store.Feed) {
	ui.Row(c).FillWidth().Gap(12).Margin(0, 0, 24).Children(func() {
		var image ui.ImageSource
		if v.favicons != nil {
			image = v.favicons.get(feed.Icon)
		}
		if image != nil {
			ui.Image(c, image).Width(64).Height(64).Shrink(0)
		} else {
			ui.Icon(c, globeIcon).Width(32).Height(32).Shrink(0).TextColor(c.Theme().Text)
		}
		ui.Text(c, feed.Title).FontSize(16).Bold().Wrap().Grow(1).MinWidth(0)
	})
	first := true
	section := func(key string) {
		ui.Text(c, v.text("feed.info.section."+key)).FontSize(12).Bold().Margin(0, 0, 12)
		first = true
	}
	row := func(key, value string, link bool) {
		if !first {
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
		}
		first = false
		ui.Row(c).FillWidth().Padding(8, 0).Gap(16).AlignItems(ui.Start).Children(func() {
			ui.Text(c, v.text("feed.info."+key)).Width(80).Shrink(0).FontSize(13).Wrap().TextColor(c.Theme().TextMuted)
			if link {
				parsed, err := url.Parse(value)
				valid := err == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https")
				cursor := ui.CursorPointer
				if !valid {
					cursor = ui.CursorNotAllowed
				}
				ui.ButtonBase(c).Grow(1).MinWidth(0).Padding(0).Justify(ui.Start).Background(ui.Transparent).TextColor(c.Theme().Accent).Cursor(cursor).Role(ui.RoleLink).Label(value).Tooltip(value).Disabled(!valid).Children(func() { ui.Text(c, value).Grow(1).MinWidth(0).Wrap() }).OnClick(func() {
					c.OpenURLThen(value, func(err error) {
						if err != nil {
							v.treeEdit.failure = err.Error()
						}
					})
				})
			} else if key == "statusLabel" {
				color := c.Theme().Success
				if feed.Status == "paused" {
					color = c.Theme().Warning
				}
				if feed.Status == "error" {
					color = c.Theme().Danger
				}
				ui.Row(c).Padding(2, 8).Gap(4).Radius(12).Background(color.Alpha(0.12)).Children(func() {
					ui.Box(c).Width(6).Height(6).Radius(3).Background(color)
					ui.Text(c, value).FontSize(12).TextColor(color)
				})
			} else {
				text := ui.Text(c, value).Wrap().Grow(1).MinWidth(0)
				if key == "lastError" {
					text.TextColor(c.Theme().Danger).Role(ui.RoleAlert)
				}
			}
		})
	}
	count := func(key string, n int) string {
		return i18n.Text(v.settings.Language, "feed.info."+key, map[string]string{"count": strconv.Itoa(n)})
	}
	section("basic")
	if feed.Description != "" {
		row("description", feed.Description, false)
	}
	row("feedUrl", feed.URL, true)
	if feed.Link != "" {
		row("siteLink", feed.Link, true)
	}
	category := v.text("native.uncategorized")
	if feed.CategoryID != nil {
		for _, item := range v.categories {
			if item.ID == *feed.CategoryID {
				category = item.Name
			}
		}
	}
	row("category", category, false)
	row("statusLabel", v.text("feed.info.status."+feed.Status), false)
	ui.Box(c).Height(20)
	section("stats")
	interval := v.text("feed.info.intervalManual")
	if feed.UpdateInterval > 0 {
		interval = count("intervalUnit", feed.UpdateInterval)
	}
	row("updateInterval", interval, false)
	row("maxItems", count("itemUnit", feed.MaxItems), false)
	row("unreadCount", count("itemUnit", v.unread[feed.ID]), false)
	ui.Box(c).Height(20)
	section("time")
	now := time.Now()
	row("createdAt", relativeTime(v.settings.Language, feed.CreatedAt, now), false)
	updated := v.text("time.never")
	if feed.LastUpdated != nil {
		updated = relativeTime(v.settings.Language, *feed.LastUpdated, now)
	}
	row("lastUpdated", updated, false)
	if feed.Status == "error" || feed.ErrorCount > 0 && feed.LastError != nil {
		ui.Box(c).Height(20)
		section("error")
		row("errorCount", strconv.Itoa(feed.ErrorCount), false)
		if feed.LastError != nil {
			row("lastError", *feed.LastError, false)
		}
	}
}
