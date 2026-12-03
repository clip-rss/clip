package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
)

func TestProbeUpdateSourceScenariosAndDownloadDenied(t *testing.T) {
	source := &probeUpdateSource{}
	if _, err := source.Manifest(context.Background(), false); err == nil {
		t.Fatal("failure scenario succeeded")
	}
	for mode, want := range map[int32]string{1: "0.0.1", 2: "99.0.0"} {
		source.mode.Store(mode)
		body, err := source.Manifest(context.Background(), false)
		if err != nil {
			t.Fatal(err)
		}
		var manifest struct {
			Version string `json:"version"`
		}
		err = json.NewDecoder(body).Decode(&manifest)
		body.Close()
		if err != nil || manifest.Version != want {
			t.Fatalf("manifest=%+v error=%v", manifest, err)
		}
	}
	if body, err := source.Open(context.Background(), "https://example.com/update"); err == nil || body != nil {
		t.Fatal("download was allowed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := source.Manifest(ctx, false); err == nil {
		t.Fatal("cancellation ignored")
	}
}

func TestProbeProgressFailsBeforeCompleteAndCanRetry(t *testing.T) {
	source := &probeUpdateSource{}
	for range 2 {
		body, err := source.Open(context.Background(), "probe:progress-failure")
		if err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(io.Discard, body)
		body.Close()
		if err == nil || n != 512*1024 {
			t.Fatalf("bytes=%d error=%v", n, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	body, _ := source.Open(ctx, "probe:progress-failure")
	cancel()
	if _, err := body.Read(make([]byte, 1)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	body.Close()
	body.Close()
	body, _ = source.Open(context.Background(), "probe:progress-failure")
	body.Close()
	if _, err := body.Read(make([]byte, 1)); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("close: %v", err)
	}
}
