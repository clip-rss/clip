package runtime

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func testPathsAt(root string) Paths {
	return Paths{Root: root, Database: filepath.Join(root, "clip.db"), SyncKey: filepath.Join(root, ".synckey"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")}
}

func TestIsolatedPathsRejectProductionAliases(t *testing.T) {
	production := testPathsAt(t.TempDir())
	if _, err := IsolatedPaths(production.Root, production); err == nil {
		t.Fatal("production root accepted")
	}
	if runtime.GOOS == "windows" {
		if _, err := IsolatedPaths(strings.ToUpper(production.Root), production); err == nil {
			t.Fatal("case alias accepted")
		}
	}
	if err := os.WriteFile(production.Database, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	isolated := t.TempDir()
	if err := os.Link(production.Database, filepath.Join(isolated, "clip.db")); err != nil {
		t.Fatal(err)
	}
	if _, err := IsolatedPaths(isolated, production); err == nil {
		t.Fatal("hard-linked production database accepted")
	}
}

func TestIsolatedPathsResolveLinkedParent(t *testing.T) {
	production := testPathsAt(t.TempDir())
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(production.Root, alias); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if _, err := IsolatedPaths(alias, production); err == nil {
		t.Fatal("linked production root accepted")
	}
	other := testPathsAt(t.TempDir())
	p, err := IsolatedPaths(filepath.Join(alias, "new", "profile"), other)
	if err != nil {
		t.Fatal(err)
	}
	if p.Root != filepath.Join(production.Root, "new", "profile") {
		t.Fatalf("parent link not resolved: %s", p.Root)
	}
}

func TestIsolatedPathsDoNotCreateDirectories(t *testing.T) {
	root := filepath.Join(t.TempDir(), "new", "profile")
	p, err := IsolatedPaths(root, testPathsAt(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if p.Root != root {
		t.Fatalf("unexpected isolated root %s", p.Root)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("validation wrote data: %v", err)
	}
}

func TestPathsContract(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	p.Database = filepath.Join(p.Root, "clip.db")
	p.SyncKey = filepath.Join(p.Root, ".synckey")
	p.Fonts = filepath.Join(p.Root, "fonts")
	p.Logs = filepath.Join(p.Root, "logs")
	if err := p.Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{p.Root, p.Fonts, p.Logs} {
		if _, err := filepath.Abs(d); err != nil {
			t.Fatal(err)
		}
	}
}
