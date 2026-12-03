package runtime

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/clip-rss/clip/internal/store"
)

func TestNativeStartupAppliesStagedRestoreAfterOwnership(t *testing.T) {
	p := testPathsAt(t.TempDir())
	s, err := OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	feed := store.Feed{URL: "https://example.test/original", Title: "Original", Status: "paused"}
	if err := s.Store.CreateFeed(&feed); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := s.Store.BackupTo(backup); err != nil {
		t.Fatal(err)
	}
	later := store.Feed{URL: "https://example.test/later", Title: "Later", Status: "paused"}
	if err := s.Store.CreateFeed(&later); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.StageRestore(backup, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenServices(p); !errors.Is(err, ErrDatabaseInUse) {
		t.Fatalf("restore startup bypassed database ownership: %v", err)
	}
	feeds, err := s.Store.ListFeeds()
	if err != nil || len(feeds) != 2 {
		t.Fatal("contending startup replaced live database")
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, err = OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	feeds, err = s.Business.Feeds.ListFeeds()
	if err != nil || len(feeds) != 1 || feeds[0].URL != feed.URL {
		t.Fatalf("staged restore not applied: %v", err)
	}
	if _, err := os.Stat(p.Database + ".pending"); !os.IsNotExist(err) {
		t.Fatalf("pending restore not consumed: %v", err)
	}
}

func TestInvalidPendingRestorePreservesDatabaseAndReleasesOwnership(t *testing.T) {
	p := testPathsAt(t.TempDir())
	s, err := OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(p.Database)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.Database+".pending", []byte("interrupted restore copy"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenServices(p); err == nil {
		t.Fatal("corrupt pending database accepted")
	}
	after, err := os.ReadFile(p.Database)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("invalid pending restore overwrote original database")
	}
	lock, err := AcquireDatabaseLock(p.Database)
	if err != nil {
		t.Fatalf("failed startup retained ownership: %v", err)
	}
	defer lock.Close()
}
