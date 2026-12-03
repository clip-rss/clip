//go:build !windows

package main

import (
	"context"
	"github.com/egoist/mygo"
)

func (p *nativePlatform) SetUnread(ctx context.Context, count int, enabled bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !enabled || count < 0 {
		count = 0
	}
	// The first unread query runs before App.Run has initialized the backend;
	// calling SetBadgeCount there panics. Defer to readiness, and if the app is
	// already running this is scheduled on the main thread immediately.
	mygo.App.WhenReady(func() { mygo.App.SetBadgeCount(count) })
	return nil
}
