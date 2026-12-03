package runtime

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/clip-rss/clip/internal/secret"
	"github.com/clip-rss/clip/internal/store"
)

// The fixture is a prepared, closed, desensitized SQLite copy. Never point this
// test at a live profile: only copies are opened by application code.
func TestPreparedLegacyFixtureCompatibility(t *testing.T) {
	source := os.Getenv("CLIP_LEGACY_FIXTURE")
	if source == "" {
		t.Skip("set CLIP_LEGACY_FIXTURE to the prepared desensitized fixture")
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	p := Paths{Root: root, Database: filepath.Join(root, "clip.db"), SyncKey: filepath.Join(root, ".synckey"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")}
	// Match the current legacy entry's settings initialization before testing
	// native compatibility, including its default/interval migration behavior.
	raw, err := sql.Open("sqlite", p.Database)
	if err != nil {
		t.Fatal(err)
	}
	var appSettings int
	if err := raw.QueryRow("SELECT count(*) FROM settings WHERE key='app'").Scan(&appSettings); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("prepared fixture app settings rows before legacy initialization: %d", appSettings)
	baseline, err := store.NewWithPath(p.Database)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := baseline.GetSettings(); err != nil {
		t.Fatal(err)
	}
	if err := baseline.Close(); err != nil {
		t.Fatal(err)
	}
	before := fixtureTables(t, p.Database)
	assets := fixtureAssets(t, root)
	legacyCipher, err := secret.NewCipher(p.SyncKey)
	if err != nil {
		t.Fatal(err)
	}
	token, err := legacyCipher.Encrypt("migration compatibility challenge")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		s, err := OpenServices(p)
		if err != nil {
			t.Fatal(err)
		}
		if s.CredentialError != nil {
			t.Fatal(s.CredentialError)
		}
		plain, err := s.Cipher.Decrypt(token)
		if err != nil || plain != "migration compatibility challenge" {
			t.Fatal("copied credential key incompatible")
		}
		feeds, err := s.API().Feeds()
		if err != nil || len(feeds) == 0 {
			t.Fatalf("fixture feeds unavailable: %v", err)
		}
		// Do not start the scheduler: opening compatibility must not refresh
		// subscriptions or contact the fixture's source URLs.
		if err := s.Close(context.Background()); err != nil {
			t.Fatal(err)
		}
		if after := fixtureTables(t, p.Database); !reflect.DeepEqual(before, after) {
			for name, hash := range before {
				if after[name] != hash {
					t.Errorf("native open changed table %s", name)
				}
			}
			for name := range after {
				if _, ok := before[name]; !ok {
					t.Errorf("native open added table %s", name)
				}
			}
			t.FailNow()
		}
	}
	legacy, err := store.NewWithPath(p.Database)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.GetSettings(); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, fixtureTables(t, p.Database)) {
		t.Fatal("legacy reopen changed table contents")
	}
	if !reflect.DeepEqual(assets, fixtureAssets(t, root)) {
		t.Fatal("key or font files changed")
	}
	t.Logf("preserved %d SQLite tables and %d key/font assets across two native opens and legacy reopen", len(before), len(assets))
}

func fixtureTables(t *testing.T, path string) map[string][32]byte {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var integrity string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("fixture integrity: %s %v", integrity, err)
	}
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type='table' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	result := map[string][32]byte{}
	for _, name := range names {
		r, err := db.Query(`SELECT * FROM "` + strings.ReplaceAll(name, `"`, `""`) + `"`)
		if err != nil {
			t.Fatal(err)
		}
		cols, err := r.Columns()
		if err != nil {
			t.Fatal(err)
		}
		var records []string
		for r.Next() {
			values := make([]any, len(cols))
			pointers := make([]any, len(cols))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := r.Scan(pointers...); err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(values)
			if err != nil {
				t.Fatal(err)
			}
			records = append(records, string(body))
		}
		if err := r.Err(); err != nil {
			t.Fatal(err)
		}
		r.Close()
		sort.Strings(records)
		result[name] = sha256.Sum256([]byte(fmt.Sprint(cols) + "\n" + strings.Join(records, "\n")))
	}
	return result
}

func fixtureAssets(t *testing.T, root string) map[string][32]byte {
	t.Helper()
	result := map[string][32]byte{}
	for _, asset := range []string{".synckey", "fonts"} {
		err := filepath.WalkDir(filepath.Join(root, asset), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			result[rel] = sha256.Sum256(body)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return result
}
