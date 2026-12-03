package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/clip-rss/clip/internal/fetcher"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFontPlatformDirectoryAndProgress(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	var opened string
	var event string
	var payload map[string]any
	ctx, cancel := context.WithCancel(context.Background())
	s := NewFontServiceWithPlatform(nil, nil, FontPlatform{Context: ctx, Directory: root,
		OpenDirectory: func(path string) error { opened = path; return nil },
		Emit:          func(name string, data any) { event = name; payload = data.(map[string]any) },
	})
	if err := s.OpenFontDirectory("fixture"); err != nil {
		t.Fatal(err)
	}
	if opened != filepath.Join(root, "fixture") {
		t.Fatalf("opened wrong directory: %q", opened)
	}
	emitFontProgress(s.emit, "fixture", 50, 100)
	if event != FontDownloadProgressEvent || payload["id"] != "fixture" || payload["percent"] != 50 {
		t.Fatal("progress contract changed")
	}
	cancel()
	if !errors.Is(s.requestContext().Err(), context.Canceled) {
		t.Fatal("font request lost lifetime cancellation")
	}
	if err := s.OpenFontDirectory("../escape"); err == nil {
		t.Fatal("unsafe directory accepted")
	}
}

func TestFontCatalogUsesDownloadClientAcrossRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/catalog" {
			http.Redirect(w, r, "/asset", http.StatusFound)
			return
		}
		time.Sleep(50 * time.Millisecond)
		_ = json.NewEncoder(w).Encode(FontCatalog{Version: 1})
	}))
	defer srv.Close()
	feed := fetcher.NewClient(fetcher.WithTimeout(time.Millisecond), fetcher.WithMaxRetry(0))
	s := NewFontServiceWithPlatform(feed, srv.Client(), FontPlatform{})
	s.catalogURL = srv.URL + "/catalog"
	if _, err := s.FetchFontCatalog(); err != nil {
		t.Fatalf("font catalog inherited feed timeout: %v", err)
	}
}

func TestFontDownloadPerRequestCancellationLeavesNoInstalledFile(t *testing.T) {
	started := make(chan struct{})
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/catalog" {
			_ = json.NewEncoder(w).Encode(FontCatalog{Version: 1, Fonts: []FontDef{{ID: "fixture", Name: "Fixture", URL: srv.URL, Files: []FontFile{{File: "font.ttf", Size: 10, SHA256: "fixture"}}}}})
			return
		}
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	root := t.TempDir()
	s := NewFontServiceWithPlatform(fetcher.NewClient(), srv.Client(), FontPlatform{Directory: root})
	s.catalogURL = srv.URL + "/catalog"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- DownloadFontContext(ctx, s, "fixture") }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("font asset request did not start")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("download cancellation: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("download did not cancel")
	}
	if _, err := os.Stat(filepath.Join(root, "fixture", "font.ttf")); !os.IsNotExist(err) {
		t.Fatalf("canceled font installed: %v", err)
	}
	// Canceling one request must not permanently stop the shared service.
	if _, err := s.FetchFontCatalog(); err != nil {
		t.Fatalf("request cancellation disabled service: %v", err)
	}
}

func TestFontCatalogRequestCancelsWithPlatformLifetime(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := NewFontServiceWithPlatform(fetcher.NewClient(), srv.Client(), FontPlatform{Context: ctx})
	s.catalogURL = srv.URL
	result := make(chan error, 1)
	go func() { _, err := s.FetchFontCatalog(); result <- err }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("catalog request did not start")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("catalog request survived cancellation")
	}
}

func TestStopFontRequestsCancelsAndRejectsNewWork(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	s := NewFontServiceWithPlatform(fetcher.NewClient(), srv.Client(), FontPlatform{})
	s.catalogURL = srv.URL
	result := make(chan error, 1)
	go func() { _, err := s.FetchFontCatalog(); result <- err }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("catalog did not start")
	}
	StopFontRequests(s)
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("stop result: %v", err)
	}
	if _, err := s.FetchFontCatalog(); !errors.Is(err, context.Canceled) {
		t.Fatalf("catalog after stop: %v", err)
	}
	if err := s.DownloadFont("fixture"); !errors.Is(err, context.Canceled) {
		t.Fatalf("download after stop: %v", err)
	}
}
