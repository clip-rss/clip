package main

import (
	"database/sql"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestReaderNoteDebouncesFramesAndFlushesBeforeSwitch(t *testing.T) {
	v, next := actionFixture(t)
	v.selectArticle(v.items[0].ID)
	next()
	id := v.selected.ID
	v.noteOpen = true
	tt := ui.NewTester(v.readerPane, 800, 600)
	if err := tt.Click(v.text("note.placeholder")); err != nil {
		t.Fatal(err)
	}
	tt.Type("Draft for article one")
	tt.Frame()
	got, err := v.services.Store.GetItem(id)
	if err != nil || got.Note != "" {
		t.Fatalf("frame saved before debounce: %+v %v", got, err)
	}
	next() // debounce callback, delivered on the UI thread
	next() // refreshed list/search markers
	got, err = v.services.Store.GetItem(id)
	if err != nil || got.Note != v.note || got.Note == "" {
		t.Fatalf("debounce lost note: %+v %v", got, err)
	}
	tt.Type(" plus a final edit")
	other := v.items[1].ID
	v.selectArticle(other)
	next()
	next()
	got, err = v.services.Store.GetItem(id)
	if err != nil || got.Note != "Draft for article one plus a final edit" {
		t.Fatalf("navigation lost last edit: %+v %v", got, err)
	}
	if v.selected.ID != other || v.note != v.selected.Note {
		t.Fatal("draft leaked to next article")
	}
}

func TestReaderNoteFailureKeepsDraftAndDatabaseUntilRetry(t *testing.T) {
	v, next := actionFixture(t)
	v.selectArticle(v.items[0].ID)
	next()
	// A real SQLite failure also exercises FTS and the list's persisted marker.
	db, err := sql.Open("sqlite", v.services.Store.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TRIGGER reject_note BEFORE UPDATE OF note ON items BEGIN SELECT RAISE(ABORT, 'note write rejected'); END`); err != nil {
		t.Fatal(err)
	}
	v.note = "Unsaved draft"
	oldID := v.selected.ID
	v.selectArticle(v.items[1].ID)
	if v.selected.ID != oldID || v.selectionLoading || v.noteError == "" || !v.noteOpen {
		t.Fatal("failed save navigated or hid failure")
	}
	if v.selected.Note != "" || v.note != "Unsaved draft" {
		t.Fatal("failed save changed committed note or discarded draft")
	}
	tt := ui.NewTester(v.readerPane, 800, 600)
	if !tt.HasText(v.noteError) {
		t.Fatal("failure not visible in note drawer")
	}
	if _, err := db.Exec(`DROP TRIGGER reject_note`); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.text("native.retry")); err != nil {
		t.Fatal(err)
	}
	next()
	got, err := v.services.Store.GetItem(oldID)
	if err != nil || got.Note != "Unsaved draft" || v.noteError != "" {
		t.Fatalf("retry failed: %+v %v", got, err)
	}
}
