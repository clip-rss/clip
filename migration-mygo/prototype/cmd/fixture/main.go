// fixture makes a consistent, scrubbed copy without opening the user's store
// through application migrations. Output must be a new directory.
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/clip-rss/clip/internal/secret"
	_ "modernc.org/sqlite"
)

func main() {
	source := flag.String("source", "", "explicit source Clip directory (read only)")
	output := flag.String("output", "", "new private output directory")
	flag.Parse()
	if *source == "" || *output == "" {
		log.Fatal("-source and -output are required")
	}
	if err := run(*source, *output); err != nil {
		log.Fatal(err)
	}
}

type state struct {
	UserVersion     int            `json:"userVersion"`
	ApplicationID   int            `json:"applicationId"`
	Counts          map[string]int `json:"counts"`
	ProtectedSHA256 string         `json:"protectedSHA256"`
}

func inspect(db *sql.DB) (state, error) {
	s := state{Counts: map[string]int{}}
	if err := db.QueryRow("PRAGMA user_version").Scan(&s.UserVersion); err != nil {
		return s, err
	}
	if err := db.QueryRow("PRAGMA application_id").Scan(&s.ApplicationID); err != nil {
		return s, err
	}
	for _, table := range []string{"feeds", "feed_categories", "items", "seen_items"} {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
			return s, err
		}
		s.Counts[table] = n
	}
	rows, err := db.Query("SELECT id,feed_id,is_read,is_starred,coalesce(cast(read_at AS TEXT),''),length(coalesce(note,''))>0,length(coalesce(full_content,''))>0 FROM items ORDER BY id")
	if err != nil {
		return s, err
	}
	defer rows.Close()
	h := sha256.New()
	for rows.Next() {
		var id, feedID, read, star, note, full int64
		var readAt string
		if err := rows.Scan(&id, &feedID, &read, &star, &readAt, &note, &full); err != nil {
			return s, err
		}
		fmt.Fprintf(h, "%d,%d,%d,%d,%q,%d,%d\n", id, feedID, read, star, readAt, note, full)
	}
	s.ProtectedSHA256 = hex.EncodeToString(h.Sum(nil))
	return s, rows.Err()
}

func run(source, output string) error {
	// A pre-existing directory is rejected, preventing accidental reuse of a
	// real data directory or overwriting an earlier migration fixture.
	if err := os.Mkdir(output, 0700); err != nil {
		return err
	}
	src, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(source, "clip.db"))+"?mode=ro")
	if err != nil {
		return err
	}
	defer src.Close()
	path := filepath.Join(output, "clip.db")
	// SQLite's VACUUM INTO takes a consistent database snapshot including WAL.
	if _, err := src.Exec("VACUUM INTO ?", path); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	before, err := inspect(db)
	if err != nil {
		return err
	}
	if _, err := db.Exec("PRAGMA secure_delete=ON"); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, query := range []string{
		`UPDATE feeds SET url='https://example.invalid/feed/'||id,title='Feed '||id,description='',link='',icon='',last_error=CASE WHEN last_error IS NULL THEN NULL ELSE 'fixture error' END`,
		`UPDATE feed_categories SET name='Category '||id`,
		`UPDATE items SET title='Article '||id,author='Fixture',url='https://example.invalid/article/'||id,content='<p>Synthetic RSS content.</p>',summary='Synthetic summary',enclosure='',categories='[]',note=CASE WHEN length(coalesce(note,''))>0 THEN 'Synthetic note' ELSE '' END,full_content=CASE WHEN length(coalesce(full_content,''))>0 THEN '<p>Synthetic full content.</p>' ELSE '' END`,
		`UPDATE seen_items SET item_key='fixture:'||rowid`,
		// Settings may contain proxy, cookies, credentials and private URLs.
		// All are removed; this fixture does not verify preference preservation.
		`DELETE FROM settings`,
	} {
		if _, err := tx.Exec(query); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if _, err := db.Exec("INSERT INTO items_fts(items_fts) VALUES ('rebuild')"); err != nil {
		return err
	}
	if _, err := db.Exec("VACUUM"); err != nil {
		return err
	}
	var integrity string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil {
		return err
	}
	if integrity != "ok" {
		return fmt.Errorf("integrity check failed")
	}
	after, err := inspect(db)
	if err != nil {
		return err
	}
	if before.ProtectedSHA256 != after.ProtectedSHA256 {
		return fmt.Errorf("protected fields changed")
	}
	if err := copyFile(filepath.Join(source, ".synckey"), filepath.Join(output, ".synckey")); err != nil {
		return err
	}
	cipher, err := secret.NewCipher(filepath.Join(output, ".synckey"))
	if err != nil {
		return err
	}
	token, err := cipher.Encrypt("synthetic-fixture-password")
	if err != nil {
		return err
	}
	plain, err := cipher.Decrypt(token)
	if err != nil || plain != "synthetic-fixture-password" {
		return fmt.Errorf("copied key roundtrip failed")
	}
	fontCount := 0
	fontRoot := filepath.Join(source, "fonts")
	if err := filepath.WalkDir(fontRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink not accepted in font fixture")
		}
		rel, err := filepath.Rel(fontRoot, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(output, "fonts", rel)
		if d.IsDir() {
			return os.MkdirAll(dest, 0700)
		}
		if err := copyFile(path, dest); err != nil {
			return err
		}
		fontCount++
		return nil
	}); err != nil {
		return err
	}
	report := struct {
		Before       state  `json:"before"`
		After        state  `json:"after"`
		Integrity    string `json:"integrity"`
		KeyRoundtrip bool   `json:"copiedKeyRoundtrip"`
		FontFiles    int    `json:"fontFiles"`
	}{before, after, integrity, true, fontCount}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(output, "manifest.json"), data, 0600); err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
