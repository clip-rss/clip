package api

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBackupShutdownCancelsActiveAndQueuedRequestsAndJoins(t *testing.T) {
	s := &OPMLBackupService{}
	ctx, done, err := s.operationContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	queued := make(chan error, 1)
	go func() {
		_, finish, err := s.operationContext(context.Background())
		if finish != nil {
			finish()
		}
		queued <- err
	}()
	stopped := make(chan struct{})
	go func() { s.stop(); close(stopped) }()
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not cancel active backup")
	}
	select {
	case <-stopped:
		t.Fatal("shutdown returned before active backup released database")
	default:
	}
	done()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not join queued backup")
	}
	if err := <-queued; !errors.Is(err, context.Canceled) {
		t.Fatalf("queued request: %v", err)
	}
	if _, _, err := s.operationContext(context.Background()); !errors.Is(err, context.Canceled) {
		t.Fatalf("shutdown accepted new request: %v", err)
	}
}

func TestBackupWindowCancellationDoesNotStopFutureOperations(t *testing.T) {
	s := &OPMLBackupService{}
	parent, cancel := context.WithCancel(context.Background())
	ctx, done, err := s.operationContext(parent)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("window cancellation lost")
	}
	done()
	ctx, done, err = s.operationContext(context.Background())
	if err != nil || ctx.Err() != nil {
		t.Fatalf("retry unavailable: %v", err)
	}
	done()
	s.stop()
}
