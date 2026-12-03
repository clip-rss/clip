package runtime

import (
	"context"
	"sync"
)

// RequestController cancels the previous operation whenever a newer request starts.
type RequestController struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	version uint64
}

func (c *RequestController) Begin(parent context.Context) (context.Context, uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		c.cancel()
	}
	ctx, cancel := context.WithCancel(parent)
	c.cancel = cancel
	c.version++
	return ctx, c.version
}
func (c *RequestController) Cancel() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
}
func (c *RequestController) Current() uint64 { c.mu.Lock(); defer c.mu.Unlock(); return c.version }
