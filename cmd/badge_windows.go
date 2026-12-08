//go:build windows

package main

import (
	"context"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/taskbar"
)

type platformBadge struct{}

func (p *nativePlatform) SetUnread(ctx context.Context, update clipruntime.BadgeUpdate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.window == nil {
		// The initial unread query precedes native window creation. main
		// synchronizes again once the window is attached; this is not a failure.
		return nil
	}
	return taskbar.Set(p.window.NativeHandle(), update.Count > 0)
}
