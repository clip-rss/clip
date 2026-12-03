package runtime

import (
	"context"
	"testing"
)

func TestEventBusDispatchAndQueuedUnsubscribe(t *testing.T) {
	var bus EventBus
	var queued []func()
	host := HostFuncs{UpdateFn: func(_ context.Context, fn func()) error {
		queued = append(queued, fn)
		return nil
	}}
	calls := 0
	payload := &struct{ Count int }{3}
	unsubscribe := bus.Subscribe(context.Background(), host, func(name string, data any) {
		if name != "feed:updated" || data != payload {
			t.Fatal("event payload changed")
		}
		calls++
	})
	bus.Emit("feed:updated", payload)
	if calls != 0 || len(queued) != 1 {
		t.Fatal("UI executor was bypassed")
	}
	queued[0]()
	bus.Emit("feed:updated", payload)
	unsubscribe()
	unsubscribe()
	queued[1]()
	bus.Emit("feed:updated", payload)
	if calls != 1 || len(queued) != 2 {
		t.Fatal("unsubscribed window received an event")
	}
}
