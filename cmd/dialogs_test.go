package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clip-rss/clip/api"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestDuplicateSubscriptionFeedbackFitsMinimumWindow(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			view := &runtimeView{settings: store.Settings{Language: language, Theme: "dark"}}
			view.interactions.addOpen = true
			view.interactions.feedURL = "https://example.com/feed"
			view.interactions.preview = &api.FeedPreview{Title: "Example feed", URL: view.interactions.feedURL, ItemCount: 12, AlreadyAdded: true}
			tt := ui.NewTester(func(c *ui.Context) { c.SetZoom(zoom); view.addFeedDialog(c) }, 800, 600)
			feedback, ok := tt.Find(view.text("feed.add.alreadyAdded"))
			cancel, cancelOK := tt.Find(view.text("native.cancel"))
			if !ok || !cancelOK || feedback.H <= 0 || feedback.Y < 0 || feedback.Y+feedback.H > cancel.Y || cancel.Y+cancel.H > 600.5 {
				t.Fatalf("duplicate feedback or footer clipped (%s/%g): feedback=%+v cancel=%+v", language, zoom, feedback, cancel)
			}
		}
	}
}

func TestSubscriptionCategoryMenuReturnsFocus(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		view := &runtimeView{settings: store.Settings{Language: "en", Theme: "light"}}
		view.interactions.feedCategories = []store.Category{{ID: 7, Name: "Reading"}}
		tt := ui.NewTester(view.feedCategorySelect, 400, 300)
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduce, TextScale: 1})
		if err := tt.Click(view.text("feed.add.folder")); err != nil {
			t.Fatal(err)
		}
		tt.Advance(150 * time.Millisecond)
		if err := tt.Click("Reading"); err != nil {
			t.Fatal(err)
		}
		if view.interactions.feedCategory != 7 || !tt.Focused(view.text("feed.add.folder")) {
			t.Fatal("category selection lost its value or trigger focus")
		}
		for attempt := 0; attempt < 3; attempt++ {
			if err := tt.Click(view.text("feed.add.folder")); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, ui.KeyEscape)
			if !tt.Focused(view.text("feed.add.folder")) || view.interactions.feedCategory != 7 {
				t.Fatal("rapid category dismissal lost focus or changed selection")
			}
		}
	}
}

func TestSubscriptionCategoryMenuUsesShellHighlight(t *testing.T) {
	for _, name := range []string{"light", "dark"} {
		t.Run(name, func(t *testing.T) {
			view := &runtimeView{settings: store.Settings{Language: "en", Theme: name}}
			view.interactions.feedCategories = []store.Category{{ID: 7, Name: "Reading"}}
			theme := shellTheme(name, false)
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(&theme); view.feedCategorySelect(c) }, 400, 300)
			if err := tt.Click(view.text("feed.add.folder")); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, ui.KeyDown)
			tt.Advance(150 * time.Millisecond)
			option, ok := tt.AccessByRole(ui.RoleOption, "Reading")
			if !ok || option.Bounds.H != 32 {
				t.Fatalf("category option geometry: %+v", option)
			}
			pixel := tt.Image().RGBAAt(int(option.Bounds.X+option.Bounds.W-8), int(option.Bounds.Y+16))
			if pixel.R != theme.Surface.R || pixel.G != theme.Surface.G || pixel.B != theme.Surface.B {
				t.Fatalf("category highlight differs from shell: %v", pixel)
			}
			tt.Key(0, ui.KeyEscape)
			if view.interactions.feedCategory != 0 || !tt.Focused(view.text("feed.add.folder")) {
				t.Fatal("category dismissal changed the value or lost focus")
			}
		})
	}
}

func TestSubscriptionURLClipboardActions(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		t.Run(language, func(t *testing.T) {
			view := &runtimeView{settings: store.Settings{Language: language, Theme: "light"}}
			view.interactions.addOpen = true
			tt := ui.NewTester(func(c *ui.Context) { view.shell(c, func() {}) }, 800, 600)
			tt.SetClipboard("https://example.test/rss?title=阅读")
			if err := tt.Click(view.text("feed.add.paste")); err != nil {
				t.Fatal(err)
			}
			if view.interactions.feedURL != tt.Clipboard() || !tt.Focused(view.text("feed.add.url")) {
				t.Fatal("paste lost clipboard text or input focus")
			}
			view.interactions.preview = &api.FeedPreview{URL: view.interactions.feedURL}
			view.interactions.feedError = "previous failure"
			view.interactions.feedBusy = true
			tt.Frame()
			if err := tt.Click(view.text("feed.add.clearUrl")); err != nil {
				t.Fatal(err)
			}
			if view.interactions.feedURL == "" || view.interactions.preview == nil {
				t.Fatal("busy clear action changed pending request")
			}
			view.interactions.feedBusy = false
			tt.Frame()
			if err := tt.Click(view.text("feed.add.clearUrl")); err != nil {
				t.Fatal(err)
			}
			if view.interactions.feedURL != "" || view.interactions.preview != nil || view.interactions.feedError != "" || !tt.Focused(view.text("feed.add.url")) {
				t.Fatal("clear retained stale detection or lost focus")
			}
			tt.SetClipboard("")
			if err := tt.Click(view.text("feed.add.paste")); err != nil {
				t.Fatal(err)
			}
			if view.interactions.feedBusy || view.interactions.feedURL != "" || !tt.Focused(view.text("feed.add.url")) {
				t.Fatal("empty clipboard submitted or lost focus")
			}
		})
	}
}

func TestSubscriptionSubmitRequiresDetectedNewFeed(t *testing.T) {
	view := &runtimeView{settings: store.Settings{Language: "zh", Theme: "light"}}
	view.interactions.addOpen = true
	view.interactions.feedURL = "https://example.test/rss"
	tt := ui.NewTester(func(c *ui.Context) { view.shell(c, func() {}) }, 800, 600)
	for _, duplicate := range []bool{false, true} {
		if duplicate {
			view.interactions.preview = &api.FeedPreview{URL: view.interactions.feedURL, AlreadyAdded: true}
			tt.Frame()
		}
		if err := tt.Click(view.text("native.confirm")); err != nil {
			t.Fatal(err)
		}
		if view.interactions.feedBusy || !view.interactions.addOpen {
			t.Fatal("unconfirmed or duplicate feed was submitted")
		}
	}
	// Editing a detected address invalidates its preview before addition.
	view.interactions.preview.AlreadyAdded = false
	tt.Frame()
	for step := 0; step < 8 && !tt.Focused(view.text("feed.add.url")); step++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused(view.text("feed.add.url")) {
		t.Fatal("URL input is unreachable by keyboard")
	}
	tt.Type("/changed")
	if view.interactions.preview != nil {
		t.Fatalf("edited URL retained a stale preview: url=%q focused=%t", view.interactions.feedURL, tt.Focused(view.text("feed.add.url")))
	}
	if err := tt.Click(view.text("native.confirm")); err != nil {
		t.Fatal(err)
	}
	if view.interactions.feedBusy {
		t.Fatal("edited URL bypassed detection")
	}
}

func TestAddDialogLongFailureKeepsActionsInsideMinimumWindow(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			t.Run(fmt.Sprintf("%s/%g", language, zoom), func(t *testing.T) {
				view := &runtimeView{settings: store.Settings{Language: language, Theme: "light"}}
				view.interactions.addOpen = true
				view.interactions.feedError = strings.Repeat("Unable to fetch subscription: upstream server returned an error. ", 30)
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetZoom(zoom)
					view.shell(c, func() {})
				}, 800, 600)
				for _, preview := range []bool{false, true} {
					if preview {
						view.interactions.feedError = ""
						view.interactions.preview = &api.FeedPreview{Title: strings.Repeat("Long feed title ", 100), URL: "https://example.com/" + strings.Repeat("path/", 200)}
						tt.Frame()
					}
					for _, key := range []string{"native.cancel", "native.detectFeed"} {
						if preview && key == "native.detectFeed" {
							key = "native.confirm"
						}
						bounds, ok := tt.Find(view.text(key))
						if !ok || bounds.W <= 0 || bounds.H <= 0 || bounds.X < 0 || bounds.Y < 0 || bounds.X+bounds.W > 800.5 || bounds.Y+bounds.H > 600.5 {
							t.Fatalf("action %s outside window (preview=%t): %+v found=%t", key, preview, bounds, ok)
						}
					}
				}
				if err := tt.Click(view.text("native.cancel")); err != nil {
					t.Fatal(err)
				}
				if view.interactions.addOpen {
					t.Fatal("long result prevented cancellation")
				}
			})
		}
	}
}

func TestSettingsOptionsFitMinimumWindowAcrossLanguagesAndZoom(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			t.Run(fmt.Sprintf("%s/%g", language, zoom), func(t *testing.T) {
				view := &runtimeView{settings: store.Settings{Language: language, Theme: "light"}}
				view.interactions.settingsOpen = true
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetZoom(zoom)
					view.shell(c, func() {})
				}, 800, 600)
				if tt.HasText(view.text("theme.sepia")) || tt.HasText(view.text("reader.background.sepia")) {
					t.Fatal("removed theme is still offered in settings dialog")
				}
				for _, keys := range [][]string{
					{"theme.system", "theme.light", "theme.dark"},
					{"reader.background.default", "reader.background.light", "reader.background.dark"},
				} {
					if keys[0] == "reader.background.default" {
						tt.Scroll(400, 300, 0, 160)
					}
					var previous ui.Rect
					for index, key := range keys {
						label := view.text(key)
						if strings.HasPrefix(key, "reader.background.") {
							label = view.text("reader.settings.background") + " · " + label
						}
						bounds, ok := tt.Find(label)
						if !ok || bounds.W <= 0 || bounds.X < 0 || bounds.X+bounds.W > 800.5 {
							t.Fatalf("option %s is outside window: %+v found=%t", key, bounds, ok)
						}
						if index > 0 && bounds.Y == previous.Y && bounds.X < previous.X+previous.W-0.5 {
							t.Fatalf("options overlap: %+v %+v", previous, bounds)
						}
						previous = bounds
					}
				}
			})
		}
	}
}

func TestSettingsManagementLongContentKeepsCloseReachable(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			t.Run(fmt.Sprintf("%s/%g", language, zoom), func(t *testing.T) {
				view := &runtimeView{settings: store.Settings{Language: language}, status: strings.Repeat("Management operation failed. ", 100)}
				view.interactions.managementOpen = true
				for i := 0; i < 50; i++ {
					view.fonts = append(view.fonts, api.FontDef{ID: fmt.Sprint(i), Name: "Long font family name"})
				}
				tt := ui.NewTester(func(c *ui.Context) { c.SetZoom(zoom); view.shell(c, func() {}) }, 800, 600)
				if err := tt.Click(view.text("toolbar.settings")); err != nil {
					t.Fatal(err)
				}
				tt.Advance(150 * time.Millisecond)
				closeLabel := view.text("reader.lightbox.close") + " · " + view.text("toolbar.settings")
				before, ok := tt.Find(closeLabel)
				if !ok || before.W <= 0 || before.Y+before.H > 600 {
					t.Fatalf("close outside window: %+v", before)
				}
				tt.Scroll(400, 300, 0, 100000)
				after, ok := tt.Find(closeLabel)
				if !ok || after != before {
					t.Fatalf("close moved with content: %+v -> %+v", before, after)
				}
				if err := tt.Click(closeLabel); err != nil {
					t.Fatal(err)
				}
				if view.interactions.settingsOpen || !tt.Focused(view.text("toolbar.settings")) {
					t.Fatal("close did not return focus to Settings")
				}
			})
		}
	}
}

func TestAddDialogDetectConfirmAndCancel(t *testing.T) {
	for _, keyboard := range []bool{false, true} {
		t.Run(fmt.Sprintf("keyboard=%t", keyboard), func(t *testing.T) {
			testAddDialogDetectConfirmAndCancel(t, keyboard)
		})
	}
}

func testAddDialogDetectConfirmAndCancel(t *testing.T, keyboard bool) {
	started, canceled := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			close(started)
			<-r.Context().Done()
			close(canceled)
			return
		}
		if r.URL.Path != "/rss" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<rss version="2.0"><channel><title>Dialog fixture</title><description>Local fixture</description><item><guid>entry</guid><title>Entry</title></item></channel></rss>`)
	}))
	defer server.Close()
	root := t.TempDir()
	services, err := clipruntime.OpenServices(clipruntime.Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")})
	if err != nil {
		t.Fatal(err)
	}
	defer services.Close(context.Background())
	category, err := services.Business.Categories.AddCategory("Confirmed folder", 0)
	if err != nil {
		t.Fatal(err)
	}
	view, err := newRuntimeView(services)
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 8)
	view.requests = clipruntime.NewReaderRequests(context.Background(), services, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, apply func()) error { queue <- apply; return nil }})
	defer view.requests.Close()
	applyNext := func() {
		t.Helper()
		select {
		case apply := <-queue:
			apply()
		case <-time.After(5 * time.Second):
			t.Fatal("native request did not dispatch")
		}
	}
	tt := ui.NewTester(func(c *ui.Context) { view.shell(c, func() {}) }, 1200, 800)
	openAddFeedDialog(t, tt, view)
	tt.Key(0, ui.KeyEnter)
	if view.interactions.feedBusy {
		t.Fatal("empty URL submitted a discovery request")
	}
	tt.Type(server.URL + "/rss")
	if keyboard {
		tt.Key(0, ui.KeyEnter)
	} else if err := tt.Click(view.text("native.detectFeed")); err != nil {
		t.Fatal(err)
	}
	if !view.interactions.feedBusy {
		t.Fatal("discovery did not enter busy state")
	}
	applyNext()
	tt.Frame()
	if view.interactions.preview == nil || view.interactions.preview.Title != "Dialog fixture" {
		t.Fatalf("preview missing: %s", view.interactions.feedError)
	}
	feeds, err := services.Business.Feeds.ListFeeds()
	if err != nil || len(feeds) != 0 {
		t.Fatal("discovery wrote subscriptions")
	}
	if view.interactions.feedTitle != "Dialog fixture" || len(view.interactions.feedCategories) != 1 {
		t.Fatal("confirmation did not initialize the detected name and category choices")
	}
	view.interactions.feedTitle = "  My subscription  "
	view.interactions.feedCategory = category.ID
	if keyboard {
		tt.Key(0, ui.KeyEnter)
	} else if err := tt.Click(view.text("native.confirm")); err != nil {
		t.Fatal(err)
	}
	applyNext()
	tt.Frame()
	if view.interactions.addOpen || len(view.feeds) != 1 || view.feedID != view.feeds[0].ID {
		t.Fatalf("subscription did not finish: %s", view.interactions.feedError)
	}
	if view.feeds[0].Title != "My subscription" || view.feeds[0].CategoryID == nil || *view.feeds[0].CategoryID != category.ID {
		t.Fatalf("confirmed name/category were not persisted: %+v", view.feeds[0])
	}
	applyNext() // result of the list query launched after creation
	openAddFeedDialog(t, tt, view)
	tt.Type(server.URL + "/slow")
	if err := tt.Click(view.text("native.detectFeed")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("slow request did not start")
	}
	tt.Key(0, ui.KeyEscape)
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("closing dialog did not cancel HTTP request")
	}
	if view.interactions.feedBusy || view.interactions.addOpen || !tt.Focused(view.text("sidebar.addMenu")) {
		t.Fatal("dismissed dialog retained busy state or lost focus")
	}
}

func TestSettingsFailureStaysVisibleInModalAndPreservesPreferences(t *testing.T) {
	root := t.TempDir()
	services, err := clipruntime.OpenServices(clipruntime.Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")})
	if err != nil {
		t.Fatal(err)
	}
	defer services.Close(context.Background())
	view, err := newRuntimeView(services)
	if err != nil {
		t.Fatal(err)
	}
	view.interactions.settingsOpen = true
	tt := ui.NewTester(func(c *ui.Context) { view.shell(c, func() {}) }, 1200, 800)
	before := view.settings
	if err := services.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(view.text("theme.dark")); err != nil {
		t.Fatal(err)
	}
	if view.interactions.settingsError == "" || !tt.HasText(view.interactions.settingsError) {
		t.Fatal("settings failure was hidden behind its modal")
	}
	if view.settings != before || !view.interactions.settingsOpen {
		t.Fatal("failed save changed appearance or dismissed settings")
	}
	recovered, err := clipruntime.OpenServices(clipruntime.Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")})
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close(context.Background())
	view.services = recovered
	if err := tt.Click(view.text("theme.dark")); err != nil {
		t.Fatal(err)
	}
	if view.interactions.settingsError != "" || view.status != "" || view.settings.Theme != "dark" {
		t.Fatal("successful retry retained the settings failure or did not save")
	}
	tt.Key(0, ui.KeyEscape)
	if view.interactions.settingsOpen || !tt.Focused(view.text("toolbar.settings")) {
		t.Fatal("failed-save modal did not close and return focus")
	}
}
