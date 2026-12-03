package runtime

import "context"

// BadgeSink applies the stored unread-badge preference using platform-native
// semantics (Dock count on macOS, taskbar dot on Windows).
type BadgeSink interface {
	SetUnread(context.Context, int, bool) error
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
	feeds, err := s.Store.ListFeedsWithUnread()
	if err != nil {
		return err
	}
	count := 0
	for _, feed := range feeds {
		count += feed.UnreadCount
	}
	return s.badge.SetUnread(request, count, settings.ShowUnreadBadge)
}
