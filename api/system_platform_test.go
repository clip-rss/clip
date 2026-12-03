package api

import (
	"context"
	"github.com/clip-rss/clip/internal/fetcher"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestReaderImageSaveRejectsOversizeAndCanceledOwner(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Length", "52428801")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	p := &testSystemPlatform{destination: filepath.Join(t.TempDir(), "must-not-exist.png")}
	s := &SystemService{HTTPClient: fetcher.NewClient()}
	ConfigureSystemPlatform(s, p)
	if ok, err := DownloadImageContext(context.Background(), s, srv.URL, ""); ok || err == nil {
		t.Fatal("oversize image accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if ok, err := DownloadImageContext(ctx, s, srv.URL, ""); ok || err == nil {
		t.Fatal("canceled owner accepted")
	}
	if p.filename != "" {
		t.Fatal("invalid download opened save dialog")
	}
	if _, err := os.Stat(p.destination); !os.IsNotExist(err) {
		t.Fatal("invalid download wrote file")
	}
}

type testSystemPlatform struct{ destination, filename string }

type testUpdatePlatform struct{ checked, silent int }

func (p *testUpdatePlatform) Check()                  { p.checked++ }
func (p *testUpdatePlatform) CheckSilent()            { p.silent++ }
func (p *testUpdatePlatform) ConfirmedNoUpdate() bool { return p.checked > 0 }

func TestSystemUpdatePlatform(t *testing.T) {
	s := &SystemService{}
	p := &testUpdatePlatform{}
	ConfigureSystemUpdates(s, p)
	s.CheckForUpdates()
	s.CheckForUpdatesSilent()
	if p.checked != 1 || p.silent != 1 || !s.NoUpdateFn() {
		t.Fatal("update platform actions were not preserved")
	}
	ConfigureSystemUpdates(s, nil)
	s.CheckForUpdates()
	s.CheckForUpdatesSilent()
	if p.checked != 1 || p.silent != 1 || s.NoUpdateFn != nil {
		t.Fatal("detached update platform still active")
	}
}

func TestSystemThemeAdapter(t *testing.T) {
	s := &SystemService{}
	s.SetTheme("dark") // Headless services have no window.
	var modes []string
	ConfigureSystemTheme(s, func(mode string) { modes = append(modes, mode) })
	s.SetTheme("dark")
	s.SetTheme("light")
	if len(modes) != 2 || modes[0] != "dark" || modes[1] != "light" {
		t.Fatalf("theme dispatch = %v", modes)
	}
	ConfigureSystemTheme(s, nil)
	s.SetTheme("dark")
	if len(modes) != 2 {
		t.Fatal("detached window received theme update")
	}
}

func (p *testSystemPlatform) OpenDirectory(string) error { return nil }
func (p *testSystemPlatform) SaveImage(_, filename string) (string, error) {
	p.filename = filename
	return p.destination, nil
}

func TestSystemImageDownloadInjectedPicker(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") == "" {
			t.Error("article referer lost")
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("fixture bytes"))
	}))
	defer srv.Close()
	p := &testSystemPlatform{destination: filepath.Join(t.TempDir(), "saved.png")}
	s := &SystemService{HTTPClient: fetcher.NewClient()}
	ConfigureSystemPlatform(s, p)
	if ok, err := s.DownloadImage(srv.URL+"/asset", "https://example.test/article"); err != nil || !ok {
		t.Fatalf("download %v %v", ok, err)
	}
	data, err := os.ReadFile(p.destination)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "fixture bytes" || p.filename != "asset.png" {
		t.Fatal("save content or filename changed")
	}
	p.destination = ""
	if ok, err := s.DownloadImage(srv.URL+"/asset", "https://example.test/article"); err != nil || ok {
		t.Fatal("save cancellation failed")
	}
}
