//go:build windows

package main

import (
	"context"
	"errors"
	"testing"
)

func TestBadgeQueryBeforeWindowCreationIsDeferred(t *testing.T) {
	p := &nativePlatform{}
	if err := p.SetUnread(context.Background(), 20, true); err != nil {
		t.Fatalf("initial unread query became a startup error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.SetUnread(ctx, 20, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("deferring badge swallowed shutdown cancellation: %v", err)
	}
}
