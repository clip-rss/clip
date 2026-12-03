package runtime

import (
	"context"
	"fmt"
	"sync"
)

// Component is the lifecycle contract shared by application entry points.
type Component interface {
	Start(context.Context) error
	Stop(context.Context) error
}

// Lifecycle starts components in order and stops them in reverse order. If a
// component fails to start, already-started components are stopped immediately.
type Lifecycle struct {
	mu         sync.Mutex
	components []Component
	started    int
}

func NewLifecycle(components ...Component) *Lifecycle { return &Lifecycle{components: components} }
func (l *Lifecycle) Start(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.started > 0 {
		return nil
	}
	for i, c := range l.components {
		if err := c.Start(ctx); err != nil {
			for j := i - 1; j >= 0; j-- {
				_ = l.components[j].Stop(context.WithoutCancel(ctx))
			}
			l.started = 0
			return fmt.Errorf("start component %d: %w", i, err)
		}
		l.started = i + 1
	}
	return nil
}
func (l *Lifecycle) Stop(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var first error
	for i := l.started - 1; i >= 0; i-- {
		if err := l.components[i].Stop(ctx); err != nil && first == nil {
			first = fmt.Errorf("stop component %d: %w", i, err)
		}
	}
	l.started = 0
	return first
}
