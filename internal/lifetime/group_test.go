package lifetime

import (
	"context"
	"errors"
	"testing"
)

func TestStopCancelsAndWaitsForCleanup(t *testing.T) {
	var g Group
	ctx, done, err := g.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	stopped := make(chan struct{})
	go func() { g.Stop(); close(stopped) }()
	<-ctx.Done()
	select {
	case <-stopped:
		t.Fatal("stop returned before operation cleanup")
	default:
	}
	if _, _, err := g.Begin(context.Background()); !errors.Is(err, context.Canceled) {
		t.Fatalf("new work after stop: %v", err)
	}
	done()
	done() // cleanup is idempotent
	<-stopped
	g.Stop()
}
