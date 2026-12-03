// Command upgrade-drill exercises a legacy Clip database copy with the native
// application's service stack, then restores the pre-drill snapshot. It never
// opens the daily Clip data directory: the source must be a copy and every
// write happens in the explicit work directory.
package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	_ "modernc.org/sqlite"
)

func main() {
	source := flag.String("source", "", "legacy data directory copy holding clip.db, .synckey and fonts/")
	work := flag.String("work", "", "scratch directory for the drill; must not be the daily Clip directory")
	reportPath := flag.String("report", "", "optional path for the JSON report")
	flag.Parse()
	if *source == "" || *work == "" {
		fmt.Fprintln(os.Stderr, "-source and -work are required")
		os.Exit(2)
	}
	report, err := run(*source, *work)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *reportPath != "" {
		if err := os.WriteFile(*reportPath, append(data, '\n'), 0644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	fmt.Println(string(data))
	if !report.OK {
		os.Exit(1)
	}
}

type counts map[string]int

type snapshot struct {
	UserVersion        int               `json:"userVersion"`
	ApplicationID      int64             `json:"applicationId"`
	Integrity          string            `json:"integrity"`
	Schema             map[string]string `json:"-"`
	Counts             counts            `json:"counts"`
	StatusDigest       string            `json:"statusDigest"`
	ContentDigest      string            `json:"contentDigest"`
	SettingsDigest     string            `json:"settingsDigest"`
	SettingsDigestNoUI string            `json:"settingsDigestWithoutNativeUI"`
	SettingsKeys       []string          `json:"settingsKeys"`
	Settings           map[string]string `json:"-"`
}

type drillReport struct {
	OK              bool              `json:"ok"`
	Failures        []string          `json:"failures,omitempty"`
	Source          string            `json:"source"`
	Work            string            `json:"work"`
	StartedAt       string            `json:"startedAt"`
	FinishedAt      string            `json:"finishedAt"`
	Before          snapshot          `json:"before"`
	After           snapshot          `json:"after"`
	Rollback        snapshot          `json:"rollback"`
	AddedSchema     []string          `json:"addedSchema,omitempty"`
	Removed         []string          `json:"removedSchema,omitempty"`
	UnexpectedAdded []string          `json:"unexpectedAddedSettings,omitempty"`
	ChangedSettings []string          `json:"changedSettings,omitempty"`
	Normalized      []string          `json:"normalizedSettings,omitempty"`
	FileDigests     map[string]string `json:"fileDigests"`
	Credential      bool              `json:"credentialRoundTrip"`
	UIState         bool              `json:"uiStateRoundTrip"`
	failures        []string
}

func (r *drillReport) check(name string, ok bool) {
	if !ok {
		r.failures = append(r.failures, name)
	}
}

func run(source, work string) (*drillReport, error) {
	started := time.Now()
	report := &drillReport{Source: source, Work: work, StartedAt: started.UTC().Format(time.RFC3339)}
	source, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}
	work, err = filepath.Abs(work)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(work, 0755); err != nil {
		return nil, err
	}
	if err := ensureNotDaily(work); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(work, "clip.db")
	prePath := filepath.Join(work, "pre-upgrade")
	if err := os.RemoveAll(prePath); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(prePath, 0755); err != nil {
		return nil, err
	}
	sourceDB := filepath.Join(source, "clip.db")
	if _, err := os.Stat(sourceDB); err != nil {
		return nil, fmt.Errorf("source database: %w", err)
	}
	// VACUUM INTO takes a consistent copy even if the source copy still holds a WAL.
	if err := vacuumInto(sourceDB, filepath.Join(prePath, "clip.db")); err != nil {
		return nil, fmt.Errorf("snapshot source database: %w", err)
	}
	for _, name := range []string{".synckey", "manifest.json"} {
		if err := copyFile(filepath.Join(source, name), filepath.Join(prePath, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	if err := copyDir(filepath.Join(source, "fonts"), filepath.Join(prePath, "fonts")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := copyFile(filepath.Join(prePath, "clip.db"), dbPath); err != nil {
		return nil, err
	}
	for _, name := range []string{".synckey", "manifest.json"} {
		if err := copyFile(filepath.Join(prePath, name), filepath.Join(work, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	if err := copyDir(filepath.Join(prePath, "fonts"), filepath.Join(work, "fonts")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	before, err := takeSnapshot(dbPath)
	if err != nil {
		return nil, err
	}
	report.Before = before
	report.FileDigests = map[string]string{}
	for name, hash := range digests(work) {
		report.FileDigests["before/"+name] = hash
	}

	production, err := clipruntime.ResolvePaths()
	if err != nil {
		return nil, err
	}
	paths, err := clipruntime.IsolatedPaths(work, production)
	if err != nil {
		return nil, err
	}
	services, err := clipruntime.OpenServices(paths)
	if err != nil {
		return nil, fmt.Errorf("open native services: %w", err)
	}
	func() {
		defer func() {
			if err := services.Close(context.Background()); err != nil {
				report.check("services close", false)
			}
		}()
		feeds, err := services.Business.Feeds.ListFeeds()
		report.check("list feeds", err == nil)
		report.check("feeds nonempty", err == nil && len(feeds) > 0)
		categories, err := services.Business.Categories.ListCategories()
		report.check("list categories", err == nil)
		_ = categories
		items, err := services.Business.Items.ListItemsLight(0, 2000, 0)
		report.check("list items", err == nil)
		report.check("items nonempty", err == nil && len(items) > 0)
		_, err = services.Business.Items.SearchItems("the", 20, 0)
		report.check("search", err == nil)
		_, err = services.Business.Items.ListUnreadItemsLight(50, 0)
		report.check("unread list", err == nil)
		_, err = services.Business.Items.ListStarredItemsLight(50, 0)
		report.check("starred list", err == nil)
		_, err = services.Business.Items.ListNotedItemsLight(50, 0)
		report.check("noted list", err == nil)
		_, err = services.Business.Items.GetUnreadCount()
		report.check("unread count", err == nil)
		if len(items) > 0 {
			item, err := services.Business.Items.GetItem(items[0].ID)
			report.check("read article", err == nil && item != nil)
			if err == nil && item != nil {
				original := item.Note
				report.check("note write", services.Business.Items.AddNote(item.ID, "phase 07 upgrade drill") == nil)
				report.check("note restore", services.Business.Items.AddNote(item.ID, original) == nil)
				report.check("star toggle", services.Business.Items.ToggleStar(item.ID) == nil)
				report.check("star restore", services.Business.Items.ToggleStar(item.ID) == nil)
			}
		}
		if services.Cipher != nil && services.CredentialError == nil {
			token, err := services.Cipher.Encrypt("phase 07 upgrade drill credential")
			plain, decErr := services.Cipher.Decrypt(token)
			report.Credential = err == nil && decErr == nil && plain == "phase 07 upgrade drill credential"
		}
		report.check("credential round trip", report.Credential)
		state, err := services.LoadUIState()
		if err == nil {
			width := state.SidebarWidth
			state.SidebarWidth = 261
			saveErr := services.SaveUIState(state)
			loaded, loadErr := services.LoadUIState()
			report.UIState = saveErr == nil && loadErr == nil && loaded.SidebarWidth == 261
			state.SidebarWidth = width
			_ = services.SaveUIState(state)
		}
		report.check("native UI state round trip", report.UIState)
	}()

	after, err := takeSnapshot(dbPath)
	if err != nil {
		return nil, err
	}
	report.After = after
	for name, hash := range digests(work) {
		if strings.HasPrefix(name, "clip.db") || strings.HasPrefix(name, "native_") {
			continue
		}
		report.FileDigests["after/"+name] = hash
	}
	report.check("integrity after upgrade", after.Integrity == "ok")
	report.check("article count preserved", after.Counts["items"] == before.Counts["items"])
	report.check("feed count preserved", after.Counts["feeds"] == before.Counts["feeds"])
	report.check("category count preserved", after.Counts["feed_categories"] == before.Counts["feed_categories"])
	report.check("seen item count preserved", after.Counts["seen_items"] == before.Counts["seen_items"])
	report.check("reading status preserved", after.StatusDigest == before.StatusDigest)
	report.check("article content preserved", after.ContentDigest == before.ContentDigest)
	missingSettings, changedSettings, normalizedSettings, unexpectedAdded := settingsDelta(before, after)
	report.ChangedSettings = changedSettings
	report.Normalized = normalizedSettings
	report.UnexpectedAdded = unexpectedAdded
	report.check("legacy settings keys preserved", len(missingSettings) == 0)
	report.check("legacy settings values preserved", len(changedSettings) == 0)
	report.check("no unexpected settings added", len(unexpectedAdded) == 0)
	report.AddedSchema, report.Removed = schemaDelta(before.Schema, after.Schema)
	report.check("credential and font files preserved", fileDigestsPreserved(report.FileDigests))
	for _, name := range []string{"fonts", ".synckey"} {
		report.check("preserved "+name, digestOf(work, name) == digestOf(prePath, name))
	}

	// Rollback drill: restore the pre-upgrade copy and confirm it is byte-for-byte
	// the data the drill started with.
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(dbPath + suffix)
	}
	if err := copyFile(filepath.Join(prePath, "clip.db"), dbPath); err != nil {
		return nil, err
	}
	rollback, err := takeSnapshot(dbPath)
	if err != nil {
		return nil, err
	}
	report.Rollback = rollback
	report.check("rollback integrity", rollback.Integrity == "ok")
	report.check("rollback counts", fmt.Sprint(rollback.Counts) == fmt.Sprint(before.Counts))
	report.check("rollback status", rollback.StatusDigest == before.StatusDigest)
	report.check("rollback content", rollback.ContentDigest == before.ContentDigest)
	report.check("rollback settings", rollback.SettingsDigest == before.SettingsDigest)

	report.Failures = report.failures
	report.OK = len(report.failures) == 0
	report.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	return report, nil
}

func ensureNotDaily(work string) error {
	production, err := clipruntime.ResolvePaths()
	if err != nil {
		return err
	}
	root, err := filepath.Abs(production.Root)
	if err != nil {
		return err
	}
	if strings.EqualFold(filepath.Clean(work), filepath.Clean(root)) {
		return fmt.Errorf("refusing to drill the daily Clip data directory %s", root)
	}
	return nil
}

func vacuumInto(source, target string) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(source)+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(`VACUUM INTO '` + strings.ReplaceAll(filepath.ToSlash(target), "'", "''") + `'`)
	return err
}

func takeSnapshot(path string) (snapshot, error) {
	var snap snapshot
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return snap, err
	}
	defer db.Close()
	if err := db.QueryRow("PRAGMA user_version").Scan(&snap.UserVersion); err != nil {
		return snap, err
	}
	if err := db.QueryRow("PRAGMA application_id").Scan(&snap.ApplicationID); err != nil {
		return snap, err
	}
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&snap.Integrity); err != nil {
		return snap, err
	}
	snap.Counts = counts{}
	for _, table := range []string{"feeds", "feed_categories", "items", "seen_items", "settings"} {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
			return snap, err
		}
		snap.Counts[table] = n
	}
	snap.Schema = map[string]string{}
	rows, err := db.Query(`SELECT name, COALESCE(sql,'') FROM sqlite_master WHERE type IN ('table','index','trigger') AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return snap, err
	}
	for rows.Next() {
		var name, sqlText string
		if err := rows.Scan(&name, &sqlText); err != nil {
			rows.Close()
			return snap, err
		}
		snap.Schema[name] = sqlText
	}
	rows.Close()
	status, err := digestQuery(db, `SELECT id, feed_id, is_read, is_starred, COALESCE(note,''), COALESCE(read_at,''), created_at FROM items ORDER BY id`)
	if err != nil {
		return snap, err
	}
	snap.StatusDigest = status
	content, err := digestQuery(db, `SELECT id, COALESCE(content,''), COALESCE(full_content,''), COALESCE(summary,''), url FROM items ORDER BY id`)
	if err != nil {
		return snap, err
	}
	snap.ContentDigest = content
	settingsRows, err := db.Query(`SELECT key, value FROM settings ORDER BY key`)
	if err != nil {
		return snap, err
	}
	snap.Settings = map[string]string{}
	h := sha256.New()
	noUI := sha256.New()
	for settingsRows.Next() {
		var key, value string
		if err := settingsRows.Scan(&key, &value); err != nil {
			settingsRows.Close()
			return snap, err
		}
		snap.SettingsKeys = append(snap.SettingsKeys, key)
		snap.Settings[key] = value
		fmt.Fprintf(h, "%s\x00%s\x00", key, value)
		if key != "native_ui_v1" {
			fmt.Fprintf(noUI, "%s\x00%s\x00", key, value)
		}
	}
	settingsRows.Close()
	snap.SettingsDigest = hex.EncodeToString(h.Sum(nil))
	snap.SettingsDigestNoUI = hex.EncodeToString(noUI.Sum(nil))
	return snap, nil
}

func digestQuery(db *sql.DB, query string) (string, error) {
	rows, err := db.Query(query)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	values := make([]any, len(columns))
	pointers := make([]any, len(columns))
	for i := range values {
		pointers[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			return "", err
		}
		for _, value := range values {
			fmt.Fprintf(h, "%v\x00", value)
		}
		fmt.Fprint(h, "\n")
	}
	return hex.EncodeToString(h.Sum(nil)), rows.Err()
}

// settingsDelta separates allowed upgrade writes from lost data:
//   - native_ui_v1 is the new resettable interface state;
//   - app may be rewritten when the native entry normalizes a removed theme or
//     reading background (decision D-08);
//   - every other legacy setting must keep its value, and new keys are unexpected.
func settingsDelta(before, after snapshot) (missing, changed, normalized, unexpectedAdded []string) {
	for key, value := range before.Settings {
		if key == "native_ui_v1" {
			continue
		}
		post, ok := after.Settings[key]
		if !ok {
			missing = append(missing, key)
			continue
		}
		if post != value {
			if key == "app" {
				normalized = append(normalized, key)
			} else {
				changed = append(changed, key)
			}
		}
	}
	for key := range after.Settings {
		if key == "native_ui_v1" || key == "app" {
			continue
		}
		if _, ok := before.Settings[key]; !ok {
			unexpectedAdded = append(unexpectedAdded, key)
		}
	}
	sort.Strings(missing)
	sort.Strings(changed)
	sort.Strings(normalized)
	sort.Strings(unexpectedAdded)
	return
}

func schemaDelta(before, after map[string]string) (added, removed []string) {
	for name, sqlText := range after {
		if prior, ok := before[name]; !ok || prior != sqlText {
			added = append(added, name)
		}
	}
	for name := range before {
		if _, ok := after[name]; !ok {
			removed = append(removed, name)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

func fileDigestsPreserved(all map[string]string) bool {
	for name, value := range all {
		if !strings.HasPrefix(name, "before/") {
			continue
		}
		if all["after/"+strings.TrimPrefix(name, "before/")] != value {
			return false
		}
	}
	return true
}

func digestOf(root, name string) string {
	var files []string
	base := filepath.Join(root, name)
	info, err := os.Stat(base)
	if err != nil {
		return ""
	}
	if !info.IsDir() {
		return fileDigest(base)
	}
	_ = filepath.WalkDir(base, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			rel, _ := filepath.Rel(root, path)
			files = append(files, rel)
		}
		return nil
	})
	sort.Strings(files)
	h := sha256.New()
	for _, rel := range files {
		fmt.Fprintf(h, "%s\x00%s\x00", filepath.ToSlash(rel), fileDigest(filepath.Join(root, rel)))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func digests(root string) map[string]string {
	result := map[string]string{}
	for _, name := range []string{".synckey", "fonts", "manifest.json"} {
		result[name] = digestOf(root, name)
	}
	return result
}

func fileDigest(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func copyFile(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", source)
	}
	output, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func copyDir(source, target string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", source)
	}
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0755)
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
			return err
		}
		return copyFile(path, destination)
	})
}
