package main

import (
	"database/sql"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSearchHistoryKeyboardDismissAndOutsideFocus(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		t.Run(fmt.Sprint(reduce), func(t *testing.T) {
			v, next := actionFixture(t)
			v.state.SearchHistory = []string{"first", "second"}
			var clicks int
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Children(func() {
					v.shell(c, func() { t.Error("refresh escaped history") })
					ui.Button(c, "Destination").OnClick(func() { clicks++ })
				})
			}, 800, 600)
			tt.SetPreferences(ui.Preferences{ReduceMotion: reduce, TextScale: 1})
			openSearchPanel(t, tt, v)
			tt.Key(0, ui.KeyDown)
			if !tt.Focused("first") {
				t.Fatal("down did not enter history")
			}
			tt.Key(0, ui.KeyDown)
			if !tt.Focused("second") {
				t.Fatal("down did not reach second history item")
			}
			tt.Key(0, ui.KeyR)
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			tt.Frame()
			if v.interactions.historyOpen || v.interactions.searchOpen || tt.Focused(v.text("toolbar.search.placeholder")) {
				t.Fatal("Escape failed to dismiss the search panel")
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, "first"); ok {
				t.Fatal("exiting history remains interactive")
			}
			if err := tt.Click("Destination"); err != nil {
				t.Fatal(err)
			}
			openSearchPanel(t, tt, v)
			if !v.interactions.historyOpen {
				t.Fatal("refocus did not reopen history")
			}
			if err := tt.Click("Destination"); err != nil {
				t.Fatal(err)
			}
			if clicks != 2 || v.interactions.historyOpen || !tt.Focused("Destination") {
				t.Fatal("outside press was swallowed or focus was stolen")
			}
			openSearchPanel(t, tt, v)
			tt.Key(0, ui.KeyEscape)
			next()
			if tt.Focused(v.text("toolbar.search.placeholder")) || v.interactions.historyOpen || v.interactions.searchOpen {
				t.Fatal("input Escape did not clear and close the search panel")
			}
		})
	}
}

func TestSearchOutsideBlankClickKeepsFocusOut(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		for _, query := range []string{"", "draft"} {
			for _, point := range [][2]float32{{500, 24}, {500, 4}, {1100, 500}} {
				t.Run(fmt.Sprintf("reduce=%t/query=%s/point=%v", reduce, query, point), func(t *testing.T) {
					v, _ := actionFixture(t)
					v.query = query
					v.state.SearchHistory = []string{"first", "second"}
					tt := ui.NewTester(func(c *ui.Context) {
						v.shell(c, func() {})
					}, 1200, 800)
					tt.SetPreferences(ui.Preferences{ReduceMotion: reduce, TextScale: 1})
					openSearchPanel(t, tt, v)
					if query == "" {
						tt.Key(0, ui.KeyDown)
						item, ok := tt.AccessByRole(ui.RoleButton, "first")
						if !ok || !item.Focused {
							t.Fatal("keyboard did not enter search history")
						}
					}
					tt.Advance(300 * time.Millisecond)
					capture := func(name string) {
						directory := os.Getenv("CLIP_NATIVE_REVIEW_IMAGES")
						if directory == "" || reduce || query != "" || point != [2]float32{1100, 500} {
							return
						}
						if err := os.MkdirAll(directory, 0755); err != nil {
							t.Fatal(err)
						}
						file, err := os.Create(filepath.Join(directory, name+".png"))
						if err != nil {
							t.Fatal(err)
						}
						encodeErr := png.Encode(file, tt.Image())
						closeErr := file.Close()
						if encodeErr != nil || closeErr != nil {
							t.Fatal(encodeErr, closeErr)
						}
					}
					capture("search-before-blank-click")
					tt.ClickAt(point[0], point[1])
					tt.Advance(300 * time.Millisecond)
					tt.Frame()
					// Pressing outside a popover closes it: no text field remains.
					input, ok := tt.AccessByRole(ui.RoleTextField, v.text("toolbar.search.placeholder"))
					if ok && input.Focused || v.interactions.historyOpen || v.interactions.searchOpen {
						t.Fatalf("blank click kept the search panel open: input=%+v history=%t open=%t", input, v.interactions.historyOpen, v.interactions.searchOpen)
					}
					if active, _ := tt.TextInputActive(); active || v.query != query {
						t.Fatal("blank click retained text input or changed the query")
					}
					capture("search-after-blank-click")
				})
			}
		}
	}
}

func TestSearchHistoryTypingAndClearReturnToFocusedHistory(t *testing.T) {
	v, next := actionFixture(t)
	v.state.SearchHistory = []string{"retained"}
	tt := ui.NewTester(func(c *ui.Context) { v.shell(c, func() {}) }, 800, 600)
	openSearchPanel(t, tt, v)
	tt.Type("draft")
	if v.interactions.historyOpen {
		t.Fatal("typing did not hide history")
	}
	if err := tt.Click(v.text("toolbar.clearSearch")); err != nil {
		t.Fatal(err)
	}
	next()
	if v.query != "" || !v.interactions.historyOpen || !tt.Focused(v.text("toolbar.search.placeholder")) {
		t.Fatal("clear failed to restore empty focused history")
	}
}

func TestSearchHistoryClearFailureRetainsDataAndRetries(t *testing.T) {
	v, _ := actionFixture(t)
	v.state.SearchHistory = []string{"retained"}
	v.state.SidebarCollapsed = true
	if err := v.services.SaveUIState(v.state); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", v.services.Store.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TRIGGER reject_history BEFORE UPDATE ON settings WHEN NEW.key = 'native_ui_v1' BEGIN SELECT RAISE(ABORT, 'History write unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func(c *ui.Context) { v.shell(c, func() {}) }, 800, 600)
	openSearchPanel(t, tt, v)
	if err := tt.Click(v.text("toolbar.clearSearchHistory")); err != nil {
		t.Fatal(err)
	}
	saved, err := v.services.LoadUIState()
	if err != nil || len(saved.SearchHistory) != 1 || len(v.state.SearchHistory) != 1 || !v.interactions.historyOpen || v.interactions.historyError == "" {
		t.Fatal("failed clear lost history or hid error")
	}
	if _, ok := tt.AccessByRole(ui.RoleAlert, v.interactions.historyError); !ok {
		t.Fatal("history write failure is not accessible")
	}
	if _, err := db.Exec(`DROP TRIGGER reject_history`); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.text("toolbar.clearSearchHistory")); err != nil {
		t.Fatal(err)
	}
	saved, err = v.services.LoadUIState()
	if err != nil || len(saved.SearchHistory) != 0 || !saved.SidebarCollapsed || saved.ListWidth != v.state.ListWidth || v.interactions.historyError != "" || v.status != "" || v.interactions.historyOpen {
		t.Fatal("retry failed or overwrote unrelated state")
	}
}

func TestSearchHistoryLongTermsFitLanguagesAndZoom(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			t.Run(fmt.Sprintf("%s/%g", language, zoom), func(t *testing.T) {
				v, _ := actionFixture(t)
				v.settings.Language = language
				term := strings.Repeat("Long search 搜索 ", 40)
				v.state.SearchHistory = []string{term, "second", "third", "fourth", "fifth"}
				tt := ui.NewTester(func(c *ui.Context) { c.SetZoom(zoom); v.shell(c, func() {}) }, 800, 600)
				openSearchPanel(t, tt, v)
				for _, label := range []string{v.text("toolbar.clearSearchHistory"), term, "fifth"} {
					bounds, ok := tt.Find(label)
					if !ok || bounds.W <= 0 || bounds.X < 0 || bounds.X+bounds.W > 800.5 || bounds.Y < 0 || bounds.Y+bounds.H > 600.5 {
						t.Fatalf("history control clipped: %s %+v", label, bounds)
					}
				}
			})
		}
	}
}
