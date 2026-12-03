//go:build windows

package nativeactivation

import (
	"context"
	"testing"
	"time"
)

func TestRunningProfileReceivesClickWithoutSecondDatabaseOpen(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	root := t.TempDir()
	b, forwarded, err := Open(ctx, root, ForProfile(root).URL(17))
	if err != nil || forwarded {
		t.Fatalf("cold activation: %v/%v", forwarded, err)
	}
	defer b.Close()
	if id := <-b.Clicks; id != 17 {
		t.Fatal("cold startup lost target")
	}
	_, forwarded, err = Open(ctx, root, ForProfile(root).URL(42))
	if err != nil || !forwarded {
		t.Fatalf("warm activation: %v/%v", forwarded, err)
	}
	select {
	case id := <-b.Clicks:
		if id != 42 {
			t.Fatalf("warm target %d", id)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("click not delivered")
	}
	_, forwarded, err = Open(ctx, root, "")
	if err != nil || !forwarded {
		t.Fatalf("second launch: %v/%v", forwarded, err)
	}
	if id := <-b.Clicks; id != 0 {
		t.Fatal("second launch selected arbitrary article")
	}
}
