// Package lifetime tracks cancellable operations that must finish before
// application resources are closed. The zero Group is ready to use.
package lifetime

import (
	"context"
	"sync"
)

type Group struct {
	mu      sync.Mutex
	stopped bool
	next    uint64
	active  map[uint64]context.CancelFunc
	wg      sync.WaitGroup
}

func (g *Group) Begin(parent context.Context) (context.Context, func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopped {
		return nil, nil, context.Canceled
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	if g.active == nil {
		g.active = make(map[uint64]context.CancelFunc)
	}
	g.next++
	id := g.next
	g.active[id] = cancel
	g.wg.Add(1)
	var once sync.Once
	return ctx, func() {
		once.Do(func() {
			cancel()
			g.mu.Lock()
			delete(g.active, id)
			g.mu.Unlock()
			g.wg.Done()
		})
	}, nil
}

// Stop rejects new work, cancels existing work, and waits for its cleanup.
// It must be called by the resource owner, outside a tracked operation.
func (g *Group) Stop() {
	g.mu.Lock()
	g.stopped = true
	for _, cancel := range g.active {
		cancel()
	}
	g.mu.Unlock()
	g.wg.Wait()
}
