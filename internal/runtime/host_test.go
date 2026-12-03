package runtime

import (
	"context"
	"testing"
)

func TestHostFuncsDefaultsAndInjection(t *testing.T) {
	called := false
	h := HostFuncs{UpdateFn: func(context.Context, func()) error { called = true; return nil }}
	if err := h.Update(context.Background(), func() {}); err != nil || !called {
		t.Fatal("update callback not invoked")
	}
	if err := (HostFuncs{}).OpenURL(context.Background(), "x"); err != nil {
		t.Fatal(err)
	}
}
