package runtime

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestDatabaseOwnershipAcrossProcesses(t *testing.T) {
	path := t.TempDir() + "/clip.db"
	owner, err := AcquireDatabaseLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	child := func(held string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDatabaseOwnershipChild$")
		cmd.Env = append(os.Environ(), "CLIP_LOCK_CHILD_PATH="+path, "CLIP_LOCK_CHILD_HELD="+held)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("lock subprocess: %v\n%s", err, output)
		}
	}
	child("yes")
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	child("no")
}

func TestDatabaseOwnershipChild(t *testing.T) {
	path := os.Getenv("CLIP_LOCK_CHILD_PATH")
	if path == "" {
		t.Skip("subprocess helper")
	}
	lock, err := AcquireDatabaseLock(path)
	if os.Getenv("CLIP_LOCK_CHILD_HELD") == "yes" {
		if lock != nil {
			_ = lock.Close()
		}
		if !errors.Is(err, ErrDatabaseInUse) {
			t.Fatalf("child bypassed ownership: %v", err)
		}
		return
	}
	if err != nil {
		t.Fatalf("released ownership unavailable: %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDatabaseLockExclusive(t *testing.T) {
	p := t.TempDir() + "/clip.db"
	a, err := AcquireDatabaseLock(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AcquireDatabaseLock(p); !errors.Is(err, ErrDatabaseInUse) {
		t.Fatalf("second owner error=%v", err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := AcquireDatabaseLock(p)
	if err != nil {
		t.Fatalf("lock not released: %v", err)
	}
	b.Close()
}
