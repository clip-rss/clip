package runtime

import (
	"context"
	"sync"
)

type EventBus struct {
	mu        sync.Mutex
	next      uint64
	listeners map[uint64]*eventListener
}
type eventListener struct {
	ctx      context.Context
	host     Host
	callback func(string, any)
}

func (b *EventBus) Subscribe(ctx context.Context, host Host, callback func(string, any)) func() {
	ctx, cancel := context.WithCancel(ctx)
	b.mu.Lock()
	if b.listeners == nil {
		b.listeners = make(map[uint64]*eventListener)
	}
	b.next++
	id := b.next
	b.listeners[id] = &eventListener{ctx, host, callback}
	b.mu.Unlock()
	return func() { cancel(); b.mu.Lock(); delete(b.listeners, id); b.mu.Unlock() }
}
func (b *EventBus) Emit(name string, data any) {
	b.mu.Lock()
	listeners := make([]*eventListener, 0, len(b.listeners))
	for _, listener := range b.listeners {
		listeners = append(listeners, listener)
	}
	b.mu.Unlock()
	for _, listener := range listeners {
		listener := listener
		if listener.ctx.Err() != nil {
			continue
		}
		apply := func() {
			if listener.ctx.Err() == nil {
				listener.callback(name, data)
			}
		}
		if listener.host != nil {
			_ = listener.host.Update(listener.ctx, apply)
		} else {
			apply()
		}
	}
}
