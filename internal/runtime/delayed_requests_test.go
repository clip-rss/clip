package runtime

import (
	"context"
	"testing"
	"time"
)

func TestWindowTimersRejectQueuedCanceledAndClosedResults(t *testing.T) {
	queue := make(chan func(), 4)
	r := NewReaderRequests(context.Background(), nil, HostFuncs{UpdateFn: func(_ context.Context, fn func()) error { queue <- fn; return nil }})
	defer r.Close()
	next := func() func() {
		t.Helper()
		select {
		case fn := <-queue:
			return fn
		case <-time.After(time.Second):
			t.Fatal("timer did not dispatch")
			return nil
		}
	}
	called := 0
	r.AfterAutoRead(0, func() { called++ })
	old := next()
	r.CancelAutoRead()
	old()
	if called != 0 {
		t.Fatal("canceled queued automatic read applied")
	}
	r.DebounceSearch(0, func() { called += 10 })
	old = next()
	r.DebounceSearch(0, func() { called++ })
	current := next()
	current()
	old()
	if called != 1 {
		t.Fatal("older debounced search applied")
	}
	r.AfterAutoRead(0, func() { called++ })
	old = next()
	r.Close()
	old()
	if called != 1 {
		t.Fatal("closed window applied automatic read")
	}
}
