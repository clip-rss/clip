package main

import (
	"context"
	"fmt"
	"image/color"
	"path/filepath"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

// The three columns now own their toolbars. Add-subscription stays in the
// sidebar header; settings and search sit in the reader toolbar group.
func TestColumnToolbarsKeepSettingsShortcutsAndSearchState(t *testing.T) {
	root := t.TempDir()
	services, err := clipruntime.OpenServices(clipruntime.Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")})
	if err != nil {
		t.Fatal(err)
	}
	defer services.Close(context.Background())
	settings, err := services.Business.Settings.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.Language, settings.Theme = "en", "system"
	settings.ReaderBackground = "dark"
	if err := services.Business.Settings.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	view, err := newRuntimeView(services)
	if err != nil {
		t.Fatal(err)
	}
	refreshed := 0
	view.refreshCurrent = func() { refreshed++ }
	tt := ui.NewTester(func(c *ui.Context) { view.shell(c, view.refreshCurrent) }, 1200, 800)
	if err := tt.Click(view.text("toolbar.settings")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Light"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Light") {
		t.Fatal("theme selection lost control focus")
	}
	if err := tt.Click("简体中文"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("简体中文") {
		t.Fatal("language label change lost control focus")
	}
	tt.Key(0, ui.KeyEscape)
	reloaded, err := newRuntimeView(services)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.settings.Theme != "light" || reloaded.settings.Language != "zh" || reloaded.settings.ReaderBackground != "dark" {
		t.Fatalf("appearance not preserved independently: %+v", reloaded.settings)
	}
	view.refreshing = true
	tt.Frame()
	_ = tt.Click(view.text("sidebar.refreshing"))
	if refreshed != 0 {
		t.Fatal("disabled refresh started another request")
	}
	view.refreshing = false
	tt.Frame()
	if err := tt.Click(view.text("sidebar.refresh")); err != nil {
		t.Fatal(err)
	}
	if refreshed != 1 {
		t.Fatal("refresh action missing")
	}
	forced := 0
	view.forceRefresh = func() { forced++ }
	tt.Key(ui.Shift, ui.KeyR)
	if forced != 1 || refreshed != 1 {
		t.Fatal("Shift+R did not route exclusively to force refresh")
	}
	// A plain slash opens the search panel; typing R or / there never routes a
	// refresh or steals input. Context shortcuts also honor native IME.
	tt.Key(0, ui.KeySlash)
	if !tt.Focused(view.text("toolbar.search.placeholder")) {
		t.Fatal("slash did not focus the search panel input")
	}
	tt.TypeKey(0, ui.KeyR, "r")
	tt.TypeKey(0, ui.KeySlash, "/")
	tt.Key(ui.Shift, ui.KeyR)
	if view.query != "r/" || refreshed != 1 || forced != 1 {
		t.Fatalf("editing shortcuts escaped search: query=%q refresh=%d", view.query, refreshed)
	}
	view.query = ""
	view.state.SearchHistory = []string{"retained"}
	if err := services.SaveUIState(view.state); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	openSearchPanel(t, tt, view)
	if !view.interactions.historyOpen {
		t.Fatal("empty focused search did not show history")
	}
	tt.Key(0, ui.KeyR)
	if refreshed != 1 {
		t.Fatal("shortcut escaped focused search history")
	}
	if err := tt.Click(view.text("toolbar.clearSearchHistory")); err != nil {
		t.Fatal(err)
	}
	saved, err := services.LoadUIState()
	if err != nil || len(saved.SearchHistory) != 0 || !tt.HasText(view.text("native.historyCleared")) {
		t.Fatalf("direct clear did not persist and display toast: state=%+v err=%v", saved, err)
	}
	tt.Key(0, ui.KeyEscape)
	if err := tt.Click(view.text("native.toggleSidebar")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyComma)
	if !view.interactions.settingsOpen {
		t.Fatal("settings shortcut did not open dialog")
	}
	if err := tt.Click(view.text("theme.dark")); err != nil {
		t.Fatal(err)
	}
	if view.settings.Theme != "dark" {
		t.Fatal("settings appearance control did not save")
	}
	tt.Key(0, ui.KeyEscape)
	if view.interactions.settingsOpen || !tt.Focused(view.text("toolbar.settings")) {
		t.Fatal("settings Escape did not restore the collapsed-sidebar trigger focus")
	}
	tt.Key(ui.Cmd, ui.KeyN)
	if !view.interactions.addOpen || !tt.Focused(view.text("feed.add.url")) {
		t.Fatal("add shortcut did not focus URL input")
	}
	tt.Type("https://example.test/rss")
	tt.Key(ui.Cmd, ui.KeyComma)
	if view.interactions.settingsOpen {
		t.Fatal("shortcut escaped editable modal")
	}
	tt.Key(0, ui.KeyEscape)
	if view.interactions.addOpen {
		t.Fatal("Escape did not close the subscription dialog")
	}
	// Reopen the sidebar so its add menu can regain trigger focus.
	if err := tt.Click(view.text("native.toggleSidebar")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(260 * time.Millisecond)
	if err := tt.Click(view.text("sidebar.addMenu")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(150 * time.Millisecond)
	if err := tt.ChooseMenuItem(view.text("sidebar.contextMenu.addFeed")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if view.interactions.addOpen || !tt.Focused(view.text("sidebar.addMenu")) {
		t.Fatal("add Escape did not restore the sidebar add trigger")
	}
	// Modal navigation never reaches controls behind the dialog.
	tt.Key(ui.Cmd, ui.KeyN)
	for _, label := range []string{view.text("feed.add.clearUrl"), view.text("native.detectFeed"), view.text("native.cancel"), view.text("native.cancel") + " · " + view.text("feed.add.title"), view.text("feed.add.url")} {
		tt.Key(0, ui.KeyTab)
		if !tt.Focused(label) {
			t.Fatalf("dialog Tab escaped expected control %q", label)
		}
	}
	tt.Key(0, ui.KeyEscape)
}

func TestReaderToolbarSettingsSitsLeftOfSearch(t *testing.T) {
	v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Title: "Article", Content: "<p>Body</p>"}}
	tt := ui.NewTester(func(c *ui.Context) { v.shell(c, func() {}) }, 1200, 800)
	settings, ok := tt.Find(v.text("toolbar.settings"))
	if !ok {
		t.Fatal("settings entry missing from the reader toolbar")
	}
	search, ok := tt.Find(v.text("native.search"))
	if !ok {
		t.Fatal("search entry missing from the reader toolbar")
	}
	if settings.X+settings.W > search.X {
		t.Fatalf("settings entry is not left of search: %+v %+v", settings, search)
	}
	reader, ok := tt.AccessByRole(ui.RoleToolbar, v.text("native.readerActions"))
	if !ok || settings.X < reader.Bounds.X || search.X+search.W > reader.Bounds.X+reader.Bounds.W {
		t.Fatalf("settings and search are not inside the reader toolbar: settings=%+v search=%+v toolbar=%+v", settings, search, reader.Bounds)
	}
}

func TestColumnToolbarsFitMinimumWindowInEveryLanguage(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			t.Run(fmt.Sprintf("%s/%g", language, zoom), func(t *testing.T) {
				view := &runtimeView{settings: store.Settings{Language: language, Theme: "system"}}
				view.state.SidebarCollapsed = false
				view.state.SidebarWidth, view.state.ListWidth = 250, 350
				view.sidebar, view.list = 250, 350
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetZoom(zoom)
					view.shell(c, func() {})
				}, 800, 600)
				for _, key := range []string{
					"native.toggleSidebar", "sidebar.sort.title", "sidebar.addMenu",
					"article.filter.all", "article.sort.newest", "native.articleActions",
					"native.readerActions",
				} {
					bounds, ok := tt.Find(view.text(key))
					if !ok || bounds.W <= 0 || bounds.H <= 0 || bounds.X < 0 || bounds.X+bounds.W > 800.5 || bounds.Y < 0 || bounds.Y+bounds.H > 600.5 {
						t.Fatalf("control %q outside minimum window: %+v found=%t", key, bounds, ok)
					}
				}
				// At these zoom levels the reader column is squeezed to nothing,
				// so the settings and search entries fold into the reader menu
				// or vanish; whichever remains must stay inside the window.
				for _, key := range []string{"toolbar.settings", "native.search"} {
					if bounds, ok := tt.Find(view.text(key)); ok {
						if bounds.X < 0 || bounds.X+bounds.W > 800.5 {
							t.Fatalf("%s escaped the window: %+v", key, bounds)
						}
					}
				}
			})
		}
	}
}

func TestColumnToolbarButtonsAreRound(t *testing.T) {
	view := &runtimeView{
		state:    clipruntime.UIState{SidebarWidth: 250, ListWidth: 350},
		settings: store.Settings{Language: "en", LiquidGlass: true},
		sidebar:  250,
		list:     350,
		selected: &store.Item{ID: 1, Title: "Article"},
	}
	view.multiSelect = true
	view.interactions.filter = "unread"
	tt := ui.NewTester(func(c *ui.Context) { view.shell(c, func() {}) }, 1240, 240)
	for _, control := range []struct {
		label string
		role  ui.Role
	}{
		{view.text("native.toggleSidebar"), ui.RoleButton},
		{view.text("sidebar.sort.title"), ui.RoleMenuButton},
		{view.text("sidebar.addMenu"), ui.RoleMenuButton},
		{"Delete (0)", ui.RoleButton},
		{view.text("sidebar.batchDelete.cancel"), ui.RoleButton},
		{view.text("article.sort.newest"), ui.RoleButton},
		{view.text("native.articleActions"), ui.RoleMenuButton},
		{view.text("reader.toolbar.star"), ui.RoleButton},
		{view.text("reader.settings.title"), ui.RoleButton},
		{view.text("toolbar.settings"), ui.RoleButton},
		{view.text("native.search"), ui.RoleButton},
	} {
		node, ok := tt.AccessByRole(control.role, control.label)
		bounds := node.Bounds
		if !ok || bounds.W != toolbarButtonSize || bounds.H != toolbarButtonSize || bounds.Y+bounds.H > shellToolbarHeight {
			t.Errorf("%q is not a round toolbar control: found=%t, bounds=%+v", control.label, ok, bounds)
		}
	}
}

func TestToolbarButtonGlassRespectsTransparencyPreferences(t *testing.T) {
	for _, test := range []struct {
		name          string
		glass, reduce bool
	}{
		{name: "glass", glass: true},
		{name: "glass disabled"},
		{name: "reduced transparency", glass: true, reduce: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			view := &runtimeView{settings: store.Settings{LiquidGlass: test.glass}}
			theme := shellTheme("light", false)
			background := ui.RGB(230, 40, 40)
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(&theme)
				ui.Box(c).Fill().Background(background).Children(func() {
					view.toolbarIconButton(c, magnifierIcon, toolbarButtonSize).Absolute().Left(16).Top(16)
				})
			}, 64, 64)
			tt.SetPreferences(ui.Preferences{ReduceTransparency: test.reduce, TextScale: 1})
			before := tt.Image().RGBAAt(32, 21)
			background = ui.RGB(40, 40, 230)
			tt.Frame()
			img := tt.Image()
			after := img.RGBAAt(32, 21)
			if test.glass && !test.reduce {
				if before == after {
					t.Fatal("glass face does not sample its backdrop")
				}
			} else {
				solid := theme.Surface
				want := color.RGBA{R: solid.R, G: solid.G, B: solid.B, A: 255}
				if before != want || after != want {
					t.Fatalf("opaque fallback did not fill the face: %v -> %v, want %v", before, after, want)
				}
			}
			corner := img.RGBAAt(16, 16)
			if corner.B < 200 || corner.R > 60 {
				t.Fatalf("button face covered a corner outside its circle: %v", corner)
			}
		})
	}
}

func TestSearchPanelWidthStableAcrossSidebarToggle(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		t.Run(fmt.Sprint(reduce), func(t *testing.T) {
			v := &runtimeView{settings: store.Settings{Language: "en"}}
			tt := ui.NewTester(func(c *ui.Context) { v.shell(c, func() {}) }, 1200, 800)
			tt.SetPreferences(ui.Preferences{ReduceMotion: reduce, TextScale: 1})
			openSearchPanel(t, tt, v)
			width := func() float32 {
				t.Helper()
				r, ok := tt.Find(v.text("toolbar.search.placeholder"))
				if !ok {
					t.Fatal("search input missing")
				}
				return r.W
			}
			if got := width(); got != 342 {
				t.Fatalf("open width = %g", got)
			}
			// Collapsing the sidebar moves the reader toolbar anchor but not
			// the panel's size; only its position may change.
			tt.Key(0, ui.KeyEscape)
			if err := tt.Click(v.text("native.toggleSidebar")); err != nil {
				t.Fatal(err)
			}
			tt.Advance(260 * time.Millisecond)
			openSearchPanel(t, tt, v)
			tt.Advance(260 * time.Millisecond)
			if got := width(); got != 342 {
				t.Fatalf("width after sidebar toggle = %g", got)
			}
			if !tt.Focused(v.text("toolbar.search.placeholder")) {
				t.Fatal("search panel lost input focus")
			}
			bounds, _ := tt.Find(v.text("toolbar.search.placeholder"))
			if bounds.X < 0 || bounds.X+bounds.W > 1200.5 {
				t.Fatalf("search panel escaped the window: %+v", bounds)
			}
			// The same entry closes the panel it opened.
			if err := tt.Click(v.text("native.search")); err != nil {
				t.Fatal(err)
			}
			tt.Advance(150 * time.Millisecond)
			if v.interactions.searchOpen {
				t.Fatal("search entry did not close its panel")
			}
		})
	}
}
