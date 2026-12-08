//go:build !windows

package main

import (
	"context"
	"errors"
	"testing"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
)

func TestBadgeQueryBeforeAppReadyIsDeferred(t *testing.T) {
	p := &nativePlatform{}
	if err := p.SetUnread(context.Background(), clipruntime.BadgeUpdate{Count: 20}); err != nil {
		t.Fatalf("initial unread query became a startup error: %v", err)
	}
	if err := p.SetUnread(context.Background(), clipruntime.BadgeUpdate{}); err != nil {
		t.Fatalf("cleared unread query became a startup error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.SetUnread(ctx, clipruntime.BadgeUpdate{Count: 20}); !errors.Is(err, context.Canceled) {
		t.Fatalf("deferring badge swallowed shutdown cancellation: %v", err)
	}
}
