//go:build !windows && !darwin

package main

import (
	"context"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/egoist/mygo"
)

type platformBadge struct{}

func (p *nativePlatform) SetUnread(ctx context.Context, update clipruntime.BadgeUpdate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// The first unread query runs before App.Run has initialized the backend;
	// calling SetBadgeCount there panics. Defer to readiness, and if the app is
	// already running this is scheduled on the main thread immediately.
	mygo.App.WhenReady(func() { mygo.App.SetBadgeCount(update.Count) })
	return nil
}
