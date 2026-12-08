package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
)

// Opt in with a freshly built executable on a machine with a desktop session.
func TestNativeWindowRefreshSmoke(t *testing.T) {
	binary := os.Getenv("CLIP_NATIVE_SMOKE_BINARY")
	if binary == "" {
		t.Skip("set CLIP_NATIVE_SMOKE_BINARY to run a real native window")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Native smoke</title><link>https://example.invalid</link><description>Local fixture</description><item><guid>native-refresh-1</guid><title>Native refreshed entry</title><link>https://example.invalid/entry</link><description>Persisted by the native window refresh</description></item></channel></rss>`))
	}))
	defer server.Close()
	directory := t.TempDir()
	database := filepath.Join(directory, "clip.db")
	st, err := store.NewWithPath(database)
	if err != nil {
		t.Fatal(err)
	}
	feed := store.Feed{URL: server.URL, Title: "Native smoke", UpdateInterval: 60, MaxItems: 100, Status: "active"}
	if err := st.CreateFeed(&feed); err != nil {
		_ = st.Close()
		t.Fatal(err)
	}
	if err := st.SetJSONSetting("native_ui_v1", clipruntime.UIState{WindowWidth: 1040, WindowHeight: 720, SidebarWidth: 260, ListWidth: 380}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, binary, "-data-dir", directory, "-smoke-refresh").CombinedOutput()
	if err != nil {
		t.Fatalf("native refresh: %v\n%s", err, output)
	}
	logs, err := filepath.Glob(filepath.Join(directory, "logs", "*"))
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for _, path := range logs {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text.Write(data)
	}
	for _, expected := range []string{"native runtime view built", "native refresh applied: feeds=1 failed=false", "native window size: 1040x720"} {
		if !strings.Contains(text.String(), expected) {
			t.Fatalf("missing %q in native log:\n%s", expected, text.String())
		}
	}
	st, err = store.NewWithPath(database)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	items, err := st.ListItemsByFeed(feed.ID, 10, 0)
	if err != nil || len(items) != 1 || items[0].Title != "Native refreshed entry" {
		t.Fatalf("native refresh did not persist fixture: items=%+v err=%v", items, err)
	}
}
