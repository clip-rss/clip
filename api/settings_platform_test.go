package api

import (
	"errors"
	"github.com/clip-rss/clip/internal/store"
	"path/filepath"
	"testing"
)

type testSettingsPlatform struct {
	path   string
	err    error
	events []string
}

func (p *testSettingsPlatform) BackupDestination(string) (string, error) { return p.path, p.err }
func (p *testSettingsPlatform) RestoreSource(string) (string, error)     { return p.path, p.err }
func (p *testSettingsPlatform) Emit(name string, _ any)                  { p.events = append(p.events, name) }

func TestSettingsInjectedBackupAndRestore(t *testing.T) {
	st := newTestStore(t)
	seedFeed(t, st, "https://example.test/feed", "Fixture")
	p := &testSettingsPlatform{path: filepath.Join(t.TempDir(), "backup.db")}
	s := NewSettingsServiceWithPlatform(st, nil, p)
	if ok, err := s.BackupDatabase(); err != nil || !ok {
		t.Fatalf("backup %v %v", ok, err)
	}
	backup, err := store.NewWithPath(p.path)
	if err != nil {
		t.Fatal(err)
	}
	feeds, err := backup.ListFeeds()
	if err != nil {
		t.Fatal(err)
	}
	if len(feeds) != 1 {
		t.Fatal("backup missing subscription")
	}
	if err := backup.Close(); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.RestoreDatabase(); err != nil || !ok {
		t.Fatalf("stage restore %v %v", ok, err)
	}
	if len(p.events) == 0 {
		t.Fatal("restore progress not emitted")
	}
	for _, event := range p.events {
		if event != DatabaseRestoreProgressEvent {
			t.Fatal("restore event name changed")
		}
	}
	p.path = ""
	if ok, err := s.BackupDatabase(); err != nil || ok {
		t.Fatal("backup cancellation failed")
	}
	if ok, err := s.RestoreDatabase(); err != nil || ok {
		t.Fatal("restore cancellation failed")
	}
	failure := errors.New("picker failed")
	p.err = failure
	if _, err := s.BackupDatabase(); !errors.Is(err, failure) {
		t.Fatal("backup picker error lost")
	}
	if _, err := s.RestoreDatabase(); !errors.Is(err, failure) {
		t.Fatal("restore picker error lost")
	}
}
