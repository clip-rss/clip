package runtime

import "context"

// Host contains the small set of platform operations used by business services.
// Keeping these operations behind an interface lets the native UI and legacy
// entry points share the same service graph without importing either toolkit.
type Host interface {
	Update(ctx context.Context, fn func()) error
	OpenURL(ctx context.Context, url string) error
	OpenDirectory(ctx context.Context, path string) error
	Notify(ctx context.Context, title, body string) error
}

// RequestGate rejects stale asynchronous results after a newer request starts.
type RequestGate struct {
	current uint64
}

func (g *RequestGate) Next() uint64 {
	g.current++
	return g.current
}

func (g *RequestGate) Current() uint64            { return g.current }
func (g *RequestGate) Accept(version uint64) bool { return version == g.current }
