package runtime

import (
	"context"
	"errors"
	"testing"
)

type testComponent struct {
	started, stopped bool
	fail             bool
	starts, stops    int
}

func (c *testComponent) Start(context.Context) error {
	c.started = true
	c.starts++
	if c.fail {
		return errors.New("boom")
	}
	return nil
}
func (c *testComponent) Stop(context.Context) error { c.stopped = true; c.stops++; return nil }
func TestLifecycleRollback(t *testing.T) {
	a, b := &testComponent{}, &testComponent{fail: true}
	l := NewLifecycle(a, b)
	if err := l.Start(context.Background()); err == nil {
		t.Fatal("expected failure")
	}
	if !a.stopped {
		t.Fatal("started component was not rolled back")
	}
	_ = l.Stop(context.Background())
	if a.stops != 1 {
		t.Fatal("rolled back component stopped twice")
	}
}

func TestLifecycleStartAndStopIdempotent(t *testing.T) {
	c := &testComponent{}
	l := NewLifecycle(c)
	for range 2 {
		if err := l.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := l.Stop(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if c.starts != 1 || c.stops != 1 {
		t.Fatalf("starts=%d stops=%d", c.starts, c.stops)
	}
}
