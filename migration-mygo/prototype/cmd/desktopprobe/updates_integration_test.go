package main

import (
	"context"
	"crypto/sha256"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

// Requires explicit production/update linker metadata, like the review executable.
func TestRealUpdaterProgressFailureAndRetry(t *testing.T) {
	if os.Getenv("CLIP_PROBE_UPDATER") != "1" {
		t.Skip("set CLIP_PROBE_UPDATER=1 and review linker metadata")
	}
	if !mygo.Updater.Enabled() {
		t.Fatal("updater must be enabled")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	source := &probeUpdateSource{}
	source.mode.Store(3)
	mygo.Updater.SetSource(source)
	defer mygo.Updater.SetSource(nil)
	for attempt := range 2 {
		up, err := mygo.Updater.Check(context.Background())
		if err != nil || up == nil {
			t.Fatalf("check: update=%v err=%v", up, err)
		}
		var last int64
		calls := 0
		err = up.Install(context.Background(), func(downloaded, total int64) {
			if downloaded < last || total != 1048576 {
				t.Errorf("progress=%d/%d last=%d", downloaded, total, last)
			}
			last = downloaded
			calls++
		})
		if err == nil || !strings.Contains(err.Error(), "模拟下载中断") || last != 524288 || calls < 2 {
			t.Fatalf("attempt=%d progress=%d calls=%d err=%v", attempt, last, calls, err)
		}
		t.Logf("attempt=%d progress=%d/1048576 callbacks=%d interrupted", attempt+1, last, calls)
	}
	up, err := mygo.Updater.Check(context.Background())
	if err != nil || up == nil {
		t.Fatalf("cancel check: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err = up.Install(ctx, func(downloaded, total int64) {
		if downloaded > 0 {
			cancel()
		}
	})
	if err == nil || !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("cancel: %v", err)
	}
	after, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(before) != sha256.Sum256(after) {
		t.Fatal("test executable changed")
	}
	t.Log("cancellation propagated; executable SHA256 unchanged")
}
