package runtime

import (
	"context"
	"fmt"
	"github.com/clip-rss/clip/internal/scheduler"
	"github.com/clip-rss/clip/internal/store"
)

// ApplicationFacade is the entry-point-neutral API used by the native UI.
type ApplicationFacade struct{ Services *Services }

func (s *Services) API() ApplicationFacade               { return ApplicationFacade{Services: s} }
func (a ApplicationFacade) Feeds() ([]store.Feed, error) { return a.Services.Store.ListFeeds() }

func (a ApplicationFacade) Item(id int64) (*store.Item, error) { return a.Services.Store.GetItem(id) }

// SaveNote persists immediately. Debouncing belongs to the window; once this
// method returns successfully there is no pending note buffer to lose on quit.
func (a ApplicationFacade) SaveNote(id int64, note string) error {
	return a.Services.Store.UpdateItemNote(id, note)
}
func (a ApplicationFacade) Items(feedID int64, limit, offset int) ([]store.ItemLight, error) {
	if feedID == 0 {
		return a.Services.Store.ListAllItemsLight(limit, offset)
	}
	return a.Services.Store.ListItemsByFeedLight(feedID, limit, offset)
}
func (a ApplicationFacade) RefreshFeed(ctx context.Context, id int64) (scheduler.RefreshResult, error) {
	request, done, err := a.Services.operations.Begin(ctx)
	if err != nil {
		return scheduler.RefreshResult{}, err
	}
	defer done()
	return a.Services.Scheduler.RefreshFeed(request, id)
}
func (a ApplicationFacade) RefreshAll(ctx context.Context) ([]scheduler.RefreshResult, error) {
	request, done, err := a.Services.operations.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	return a.Services.Scheduler.RefreshAll(request)
}

func (a ApplicationFacade) ForceRefreshAll(ctx context.Context) ([]scheduler.RefreshResult, error) {
	request, done, err := a.Services.operations.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	return a.Services.Scheduler.ForceRefreshAll(request)
}
func (a ApplicationFacade) Status() (Status, error) {
	s := a.Services.Status()
	if s.Database == "" {
		return s, fmt.Errorf("service store is unavailable")
	}
	return s, nil
}
