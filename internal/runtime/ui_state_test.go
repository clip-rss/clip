package runtime

import (
	"context"
	"reflect"
	"testing"
)

func TestUIStatePersistsWithoutChangingReadingPreferences(t *testing.T) {
	root := t.TempDir()
	p := Paths{Root: root, Database: root + "/clip.db", Fonts: root + "/fonts", Logs: root + "/logs"}
	s, err := OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.Store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	state, err := s.LoadUIState()
	if err != nil {
		t.Fatal(err)
	}
	state.SidebarWidth = 300
	state.WindowWidth, state.WindowHeight = 1440, 900
	state.ListWidth = 420
	state.SidebarCollapsed = true
	state.CollapsedCategories = map[int64]bool{42: true}
	state.FeedSort = "unreadDesc"
	if err := s.SaveUIState(state); err != nil {
		t.Fatal(err)
	}
	for _, term := range []string{"a", "b", "c", "d", "e", "f", " c "} {
		if err := s.RememberSearch(term); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, err = OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	state, err = s.LoadUIState()
	if err != nil {
		t.Fatal(err)
	}
	if state.SidebarWidth != 300 || state.ListWidth != 420 || !state.SidebarCollapsed {
		t.Fatal("layout state lost on reopen")
	}
	if !state.CollapsedCategories[42] || state.FeedSort != "unreadDesc" {
		t.Fatal("tree state lost on reopen")
	}
	if width, height := state.WindowSize(); width != 1440 || height != 900 {
		t.Fatal("window size lost on reopen")
	}
	if !reflect.DeepEqual(state.SearchHistory, []string{"c", "f", "e", "d", "b"}) {
		t.Fatalf("history: %v", state.SearchHistory)
	}
	after, err := s.Store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatal("native interface state changed application settings")
	}
}

func TestUIStateInvalidSaveDoesNotOverwriteSavedState(t *testing.T) {
	root := t.TempDir()
	s, err := OpenServices(Paths{Root: root, Database: root + "/clip.db", Fonts: root + "/fonts", Logs: root + "/logs"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	valid := UIState{SidebarWidth: 260, ListWidth: 380, SearchHistory: []string{"saved"}}
	if err := s.SaveUIState(valid); err != nil {
		t.Fatal(err)
	}
	invalid := valid
	invalid.ListWidth = 0
	if err := s.SaveUIState(invalid); err == nil {
		t.Fatal("invalid layout accepted")
	}
	got, err := s.LoadUIState()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, valid) {
		t.Fatal("invalid save overwrote previous layout")
	}
}
