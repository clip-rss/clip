package api

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOPMLExportInjectedDialog(t *testing.T) {
	st := newTestStore(t)
	seedFeed(t, st, "https://example.test/feed", "Fixture")
	dest := filepath.Join(t.TempDir(), "feeds.opml")
	svc := NewOPMLServiceWithSaveDialog(st, nil, nil, func(string) (string, error) { return dest, nil })
	ok, err := svc.ExportOPML()
	if err != nil || !ok {
		t.Fatalf("export: %v %v", ok, err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "https://example.test/feed") {
		t.Fatal("export omitted feed")
	}
	svc.saveDialog = func(string) (string, error) { return "", nil }
	if ok, err := svc.ExportOPML(); err != nil || ok {
		t.Fatal("cancel did not remain a no-op")
	}
	failure := errors.New("picker failed")
	svc.saveDialog = func(string) (string, error) { return "", failure }
	if _, err := svc.ExportOPML(); !errors.Is(err, failure) {
		t.Fatal("picker error lost")
	}
}
