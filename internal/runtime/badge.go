package runtime

import (
	"context"

	"github.com/clip-rss/clip/internal/store"
)

// BadgeSink applies the stored unread-badge preference using platform-native
// semantics (Dock count on macOS, taskbar dot on Windows).
type BadgeSink interface {
	SetUnread(context.Context, BadgeUpdate) error
}

type BadgeUpdate struct {
	Count                int
	NotificationsEnabled bool
}

func (s *Services) SyncBadge(ctx context.Context) error {
	if s.badge == nil {
		return nil
	}
	request, done, err := s.operations.Begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	settings, err := s.Store.GetSettings()
	if err != nil {
		return err
	}
	update := BadgeUpdate{NotificationsEnabled: settings.NotificationMode != store.NotifyOff}
	if settings.ShowUnreadBadge {
		feeds, err := s.Store.ListFeedsWithUnread()
		if err != nil {
			return err
		}
		for _, feed := range feeds {
			update.Count += feed.UnreadCount
		}
	}
	return s.badge.SetUnread(request, update)
}
