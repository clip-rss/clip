package runtime

import "context"

// HostFuncs adapts platform callbacks without coupling business services to a UI toolkit.
type HostFuncs struct {
	UpdateFn        func(context.Context, func()) error
	OpenURLFn       func(context.Context, string) error
	OpenDirectoryFn func(context.Context, string) error
	NotifyFn        func(context.Context, string, string) error
}

func (h HostFuncs) Update(ctx context.Context, fn func()) error {
	if h.UpdateFn == nil {
		fn()
		return nil
	}
	return h.UpdateFn(ctx, fn)
}
func (h HostFuncs) OpenURL(ctx context.Context, u string) error {
	if h.OpenURLFn == nil {
		return nil
	}
	return h.OpenURLFn(ctx, u)
}
func (h HostFuncs) OpenDirectory(ctx context.Context, p string) error {
	if h.OpenDirectoryFn == nil {
		return nil
	}
	return h.OpenDirectoryFn(ctx, p)
}
func (h HostFuncs) Notify(ctx context.Context, t, b string) error {
	if h.NotifyFn == nil {
		return nil
	}
	return h.NotifyFn(ctx, t, b)
}
