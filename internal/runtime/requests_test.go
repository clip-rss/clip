package runtime

import (
	"context"
	"testing"
	"time"
)

func TestRequestControllerCancelsPrevious(t *testing.T) {
	var c RequestController
	a, _ := c.Begin(context.Background())
	b, _ := c.Begin(context.Background())
	select {
	case <-a.Done():
	case <-time.After(time.Second):
		t.Fatal("previous request not cancelled")
	}
	c.Cancel()
	select {
	case <-b.Done():
	case <-time.After(time.Second):
		t.Fatal("current request not cancelled")
	}
}
