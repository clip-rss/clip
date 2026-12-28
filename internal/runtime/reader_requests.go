package runtime

import (
	"context"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/lifetime"
	"github.com/clip-rss/clip/internal/store"
)

// ReaderRequests owns one native window's asynchronous requests. Results are
// checked again on the UI thread, so already queued results cannot overwrite a
// newer selection. Close must finish before the window's database is closed.
type ReaderRequests struct {
	services                    *Services
	host                        Host
	ctx                         context.Context
	cancel                      context.CancelFunc
	work                        lifetime.Group
	search, article, full, font RequestController
	feed                        RequestController
	opml                        RequestController
	autoRead, debounce          RequestController
	note                        RequestController
	image                       RequestController
	settings                    RequestController
	fontPreview                 RequestController
	summary                     RequestController
	background                  RequestController
}

func NewReaderRequests(parent context.Context, services *Services, host Host) *ReaderRequests {
	ctx, cancel := context.WithCancel(parent)
	return &ReaderRequests{services: services, host: host, ctx: ctx, cancel: cancel}
}

func (r *ReaderRequests) Close() {
	r.cancel()
	r.search.Cancel()
	r.article.Cancel()
	r.full.Cancel()
	r.font.Cancel()
	r.feed.Cancel()
	r.opml.Cancel()
	r.autoRead.Cancel()
	r.debounce.Cancel()
	r.note.Cancel()
	r.image.Cancel()
	r.settings.Cancel()
	r.fontPreview.Cancel()
	r.summary.Cancel()
	r.background.Cancel()
	r.work.Stop()
}

func (r *ReaderRequests) PreviewFeed(url string, apply func(*api.FeedPreview, error)) {
	r.run(&r.feed, func(ctx context.Context) func() {
		preview, err := api.PreviewFeedContext(ctx, r.services.Business.Feeds, url)
		return func() { apply(preview, err) }
	})
}

func (r *ReaderRequests) AddFeed(url string, apply func(*store.Feed, error)) {
	r.AddConfirmedFeed(url, "", 0, apply)
}

func (r *ReaderRequests) AddConfirmedFeed(url, title string, categoryID int64, apply func(*store.Feed, error)) {
	r.run(&r.feed, func(ctx context.Context) func() {
		feed, err := api.AddNamedFeedContext(ctx, r.services.Business.Feeds, url, title, categoryID)
		return func() { apply(feed, err) }
	})
}

func (r *ReaderRequests) CancelFeed() { r.feed.Cancel() }

func (r *ReaderRequests) CancelAutoRead() { r.autoRead.Cancel() }
func (r *ReaderRequests) CancelSelection() {
	r.article.Cancel()
	r.full.Cancel()
	r.autoRead.Cancel()
	r.summary.Cancel()
}
func (r *ReaderRequests) CancelSearch() { r.search.Cancel(); r.debounce.Cancel() }

func (r *ReaderRequests) AfterAutoRead(delay time.Duration, apply func()) {
	r.after(&r.autoRead, delay, apply)
}

func (r *ReaderRequests) DebounceSearch(delay time.Duration, apply func()) {
	r.search.Cancel()
	r.after(&r.debounce, delay, apply)
}

func (r *ReaderRequests) after(gate *RequestController, delay time.Duration, apply func()) {
	r.run(gate, func(ctx context.Context) func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return func() {}
		case <-timer.C:
			return apply
		}
	})
}

func (r *ReaderRequests) ImportOPMLFile(path string, apply func(api.ImportResult, error)) {
	r.run(&r.opml, func(ctx context.Context) func() {
		var result api.ImportResult
		content, err := os.ReadFile(path)
		if err == nil {
			result, err = api.ImportOPMLContext(ctx, r.services.Business.OPML, string(content))
		}
		return func() { apply(result, err) }
	})
}

func (r *ReaderRequests) FontCatalog(apply func(*api.FontCatalog, error)) {
	r.run(&r.font, func(ctx context.Context) func() {
		catalog, err := api.FetchFontCatalogContext(ctx, r.services.Business.Fonts)
		return func() { apply(catalog, err) }
	})
}

func (r *ReaderRequests) DownloadFont(id string, apply func(error)) {
	r.run(&r.font, func(ctx context.Context) func() {
		err := api.DownloadFontContext(ctx, r.services.Business.Fonts, id)
		return func() { apply(err) }
	})
}

func (r *ReaderRequests) CancelFont() { r.font.Cancel() }

func (r *ReaderRequests) FontPreview(id string, apply func([]byte, error)) {
	r.run(&r.fontPreview, func(ctx context.Context) func() {
		data, err := api.FetchFontPreviewContext(ctx, r.services.Business.Fonts, id)
		return func() { apply(data, err) }
	})
}

func (r *ReaderRequests) CancelFontPreview() { r.fontPreview.Cancel() }

// SettingsOperation serializes a window's management requests and rejects
// results queued before cancellation or a subsequent request.
func (r *ReaderRequests) SettingsOperation(load func(context.Context) func()) {
	r.run(&r.settings, load)
}

func (r *ReaderRequests) CancelSettings() { r.settings.Cancel() }
func (r *ReaderRequests) CancelImage()    { r.image.Cancel() }

func (r *ReaderRequests) SaveReaderImage(raw, base string, apply func(error)) {
	if origin, err := url.Parse(base); err == nil && origin.Host != "" && (origin.Scheme == "http" || origin.Scheme == "https") {
		base = origin.Scheme + "://" + origin.Host + "/"
	} else {
		base = ""
	}
	r.run(&r.image, func(ctx context.Context) func() {
		_, err := api.DownloadImageContext(ctx, r.services.Business.System, raw, base)
		return func() { apply(err) }
	})
}

func (r *ReaderRequests) CancelNote() { r.note.Cancel() }

// Background runs a coalesced state reload off the UI thread. The load
// function returns the callback applied on the UI thread; a newer Background
// request cancels an older one before it can apply.
func (r *ReaderRequests) Background(load func(context.Context) func()) {
	r.run(&r.background, load)
}

func (r *ReaderRequests) DebounceNote(apply func()) {
	r.after(&r.note, 500*time.Millisecond, apply)
}

func (r *ReaderRequests) run(gate *RequestController, load func(context.Context) func()) {
	request, version := gate.Begin(r.ctx)
	ctx, done, err := r.work.Begin(request)
	if err != nil {
		return
	}
	go func() {
		defer done()
		apply := load(ctx)
		if ctx.Err() != nil {
			return
		}
		// The operation context ends when this worker returns. The queued UI
		// result instead uses the window lifetime plus the request version.
		_ = r.host.Update(r.ctx, func() {
			if r.ctx.Err() == nil && request.Err() == nil && gate.Current() == version {
				apply()
			}
		})
	}()
}

func (r *ReaderRequests) Search(feedID int64, query string, apply func([]store.Item, error)) {
	r.SearchFiltered(feedID, query, "all", apply)
}

func (r *ReaderRequests) SearchFiltered(feedID int64, query, filter string, apply func([]store.Item, error)) {
	r.run(&r.search, func(context.Context) func() {
		var items []store.Item
		var err error
		if query == "" && feedID == 0 && filter == "unread" {
			items, err = lightItems(r.services.Business.Items.ListUnreadItemsLight(2000, 0))
		} else if query == "" && feedID == 0 && filter == "starred" {
			items, err = lightItems(r.services.Business.Items.ListStarredItemsLight(2000, 0))
		} else if query == "" && feedID == 0 && filter == "hasNote" {
			items, err = lightItems(r.services.Business.Items.ListNotedItemsLight(2000, 0))
		} else if query == "" {
			items, err = lightItems(r.services.Business.Items.ListItemsLight(feedID, 2000, 0))
		} else {
			items, err = r.services.Business.Items.SearchItems(query, 2000, 0)
		}
		if err == nil {
			filtered := items[:0]
			for _, item := range items {
				if feedID != 0 && item.FeedID != feedID {
					continue
				}
				if filter == "unread" && item.IsRead || filter == "starred" && !item.IsStarred || filter == "hasNote" && strings.TrimSpace(item.Note) == "" {
					continue
				}
				if filter == "read" && !item.IsRead {
					continue
				}
				now := time.Now()
				today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
				if filter == "today" && item.PublishedAt.Before(today) {
					continue
				}
				filtered = append(filtered, item)
			}
			items = filtered
		}
		return func() { apply(items, err) }
	})
}

func (r *ReaderRequests) Select(id int64, apply func(*store.Item, error)) {
	r.full.Cancel()
	r.run(&r.article, func(context.Context) func() {
		item, err := r.services.API().Item(id)
		return func() { apply(item, err) }
	})
}

func (r *ReaderRequests) FullContent(id int64, apply func(string, error)) {
	r.run(&r.full, func(ctx context.Context) func() {
		content, err := api.FetchFullContentContext(ctx, r.services.Business.Items, id)
		return func() { apply(content, err) }
	})
}

// Summary generates or clears an AI summary for one article. force bypasses the
// cache. Switching articles cancels it through CancelSelection.
func (r *ReaderRequests) Summary(id int64, force bool, apply func(api.SummarizeResult, error)) {
	r.run(&r.summary, func(ctx context.Context) func() {
		result, err := api.GenerateSummaryContext(ctx, r.services.Business.Summary, id, force)
		return func() { apply(result, err) }
	})
}

func (r *ReaderRequests) CancelSummary() { r.summary.Cancel() }

// lightItems preserves the window result contract without loading article bodies.
// Search keeps the existing full-text service route; ordinary navigation uses
// the same lightweight queries as the legacy frontend, including its 2000 cap.
func lightItems(rows []store.ItemLight, err error) ([]store.Item, error) {
	if err != nil {
		return nil, err
	}
	items := make([]store.Item, len(rows))
	for i, row := range rows {
		items[i] = store.Item{ID: row.ID, FeedID: row.FeedID, Title: row.Title,
			Author: row.Author, PublishedAt: row.PublishedAt, UpdatedAt: row.UpdatedAt,
			URL: row.URL, Summary: row.Summary, Enclosure: row.Enclosure,
			Categories: row.Categories, IsRead: row.IsRead, IsStarred: row.IsStarred,
			ReadAt: row.ReadAt, Note: row.Note, CreatedAt: row.CreatedAt}
	}
	return items, nil
}
