//go:build windows

package main

import (
	"context"

	"github.com/clip-rss/clip/internal/taskbar"
)

func (p *nativePlatform) SetUnread(ctx context.Context, count int, enabled bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.window == nil {
		// The initial unread query precedes native window creation. main
		// synchronizes again once the window is attached; this is not a failure.
		return nil
	}
	return taskbar.Set(p.window.NativeHandle(), enabled && count > 0)
}
