package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/clip-rss/clip/internal/notify"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo"
)

func TestNativePlatformDialogAndNotificationContracts(t *testing.T) {
	ctx := context.Background()
	var saved mygo.SaveDialogOptions
	var opened mygo.OpenDialogOptions
	p := &nativePlatform{ctx: ctx, save: func(o mygo.SaveDialogOptions) (string, error) { saved = o; return "selected", nil }, open: func(o mygo.OpenDialogOptions) ([]string, error) { opened = o; return []string{"restore.db"}, nil }}
	if path, err := p.BackupDestination("en"); err != nil || path != "selected" || saved.DefaultPath != "clip-backup.db" || saved.Filters[0].Extensions[0] != "db" {
		t.Fatalf("backup picker: %+v %v", saved, err)
	}
	if _, err := p.saveOPML("en"); err != nil || saved.DefaultPath != "clip-feeds.opml" || saved.Filters[0].Extensions[0] != "opml" {
		t.Fatalf("OPML picker: %+v %v", saved, err)
	}
	if _, err := p.SaveImage("en", "article.png"); err != nil || saved.DefaultPath != "article.png" {
		t.Fatalf("image picker: %+v %v", saved, err)
	}
	if path, err := p.RestoreSource("en"); err != nil || path != "restore.db" || opened.Multiple || opened.Directory {
		t.Fatalf("restore picker: %+v %v", opened, err)
	}
	if path, err := p.openOPML("en"); err != nil || path != "restore.db" || opened.Multiple || opened.Directory || len(opened.Filters) != 1 || opened.Filters[0].Extensions[0] != "opml" {
		t.Fatalf("OPML source picker: %+v %v", opened, err)
	}
	p.open = func(mygo.OpenDialogOptions) ([]string, error) { return nil, nil }
	if path, err := p.openOPML("en"); err != nil || path != "" {
		t.Fatal("OPML picker cancellation lost")
	}
	if path, err := p.RestoreSource("en"); err != nil || path != "" {
		t.Fatal("cancel contract changed")
	}
	want := errors.New("picker failed")
	p.save = func(mygo.SaveDialogOptions) (string, error) { return "", want }
	if _, err := p.BackupDestination("en"); !errors.Is(err, want) {
		t.Fatal("picker error lost")
	}
	var note mygo.NotificationOptions
	p.send = func(got context.Context, o mygo.NotificationOptions) error {
		if got != ctx {
			t.Fatal("delivery context lost")
		}
		note = o
		return nil
	}
	if err := p.Send(notify.Message{ID: "article:42", Title: "Feed", Body: "Article"}); err != nil {
		t.Fatal(err)
	}
	if note.ID != "article:42" || note.Title != "Feed" || note.Body != "Article" {
		t.Fatalf("notification semantics lost: %+v", note)
	}
}

func TestNativePlatformServicesUseIsolatedResources(t *testing.T) {
	root := t.TempDir()
	paths := clipruntime.Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")}
	var opened string
	dest := filepath.Join(root, "feeds.opml")
	p := &nativePlatform{ctx: context.Background(), openPath: func(path string) error { opened = path; return nil }, save: func(mygo.SaveDialogOptions) (string, error) { return dest, nil }}
	s, err := clipruntime.OpenServicesWithOptions(paths, clipruntime.ServiceOptions{Platforms: p.platforms()})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	if err := s.Business.System.OpenLogDir(); err != nil {
		t.Fatal(err)
	}
	if opened != paths.Logs {
		t.Fatalf("opened another profile's logs: %s", opened)
	}
	f := store.Feed{URL: "https://example.test/rss", Title: "Native export", Status: "paused"}
	if err := s.Store.CreateFeed(&f); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Business.OPML.ExportOPML(); err != nil || !ok {
		t.Fatalf("native export: %v %v", ok, err)
	}
	body, err := os.ReadFile(dest)
	if err != nil || !strings.Contains(string(body), f.URL) {
		t.Fatal("native picker export contents missing")
	}
}
