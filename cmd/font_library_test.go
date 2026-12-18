package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/fetcher"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font/gofont/goregular"
)

func TestFontLibraryInitiallyRequestsCatalogAndRefreshesWithoutDuplicates(t *testing.T) {
	v, next := actionFixture(t)
	v.showMessage("feed.add.added", nil)
	var requests atomic.Int32
	font := api.FontDef{ID: "initial-font", Name: "Initial font"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_ = json.NewEncoder(w).Encode(api.FontCatalog{Version: 1, Fonts: []api.FontDef{font}})
	}))
	defer server.Close()
	client := server.Client()
	v.services.Business.Fonts = api.NewFontServiceWithPlatform(fetcher.NewClient(fetcher.WithHTTPClient(client)), client, api.FontPlatform{Directory: filepath.Join(filepath.Dir(v.services.Store.Path()), "fonts")})
	api.ConfigureFontSources(v.services.Business.Fonts, server.URL, "")
	v.initializeFontLibrary()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { v.fontLibraryControls(c) })
		v.renderFontFeedback(c)
	}, 680, 600)
	label := v.text("settings.fonts.refresh")
	refresh, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok || !refresh.Busy || !refresh.Disabled {
		t.Fatal("initial catalog request did not start automatically or mark refresh busy")
	}
	for _, old := range []string{"settings.fonts.title", "native.cancelFont"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, v.text(old)); ok {
			t.Fatal("font library still has its old catalog or cancel button")
		}
	}
	next()
	tt.Frame()
	if requests.Load() != 1 || !tt.HasText(font.Name) {
		t.Fatal("initial request did not populate the catalog exactly once")
	}
	if v.feedback.key != "feed.add.added" {
		t.Fatal("font catalog result overwrote the main window feedback")
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	refresh, _ = tt.AccessByRole(ui.RoleButton, label)
	if !refresh.Busy || !refresh.Disabled {
		t.Fatal("refresh button did not become busy")
	}
	tt.ClickAt(refresh.Bounds.X+refresh.Bounds.W/2, refresh.Bounds.Y+refresh.Bounds.H/2)
	next()
	tt.Frame()
	refresh, _ = tt.AccessByRole(ui.RoleButton, label)
	if requests.Load() != 2 || refresh.Busy || refresh.Disabled {
		t.Fatal("refresh duplicated its request or retained busy state after completion")
	}
}

func TestFontGroupsReflectDownloadedFilesAndDeletion(t *testing.T) {
	v, _ := actionFixture(t)
	v.fontDirectory = filepath.Join(filepath.Dir(v.services.Store.Path()), "fonts")
	downloaded := api.FontDef{ID: "downloaded-font", Name: "Downloaded Font", Preview: "preview.png"}
	available := api.FontDef{ID: "available-font", Name: "Available Font"}
	v.fonts = []api.FontDef{downloaded, available}
	for _, font := range v.fonts {
		if err := os.MkdirAll(filepath.Join(v.fontDirectory, font.ID), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(v.fontDirectory, downloaded.ID, "Regular.ttf"), goregular.TTF, 0644); err != nil {
		t.Fatal(err)
	}
	v.reloadReaderFonts()
	tt := ui.NewTester(v.fontLibraryControls, 680, 900)
	checkGroup := func(font api.FontDef, key string) {
		t.Helper()
		group, groupOK := tt.AccessByRole(ui.RoleGroup, v.text(key))
		name, nameOK := tt.AccessByRole(ui.RoleText, font.Name)
		if !groupOK || !nameOK || name.Bounds.Y < group.Bounds.Y || name.Bounds.Y+name.Bounds.H > group.Bounds.Y+group.Bounds.H {
			t.Fatalf("%s is not in %s", font.Name, key)
		}
		count := 0
		for _, element := range tt.AccessAll() {
			if element.Role == ui.RoleText && element.Name == font.Name {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("%s is displayed %d times", font.Name, count)
		}
	}
	checkGroup(downloaded, "settings.fonts.downloaded")
	checkGroup(available, "settings.fonts.notDownloaded")
	if _, ok := tt.AccessByRole(ui.RoleButton, v.text("settings.fonts.preview")); !ok {
		t.Fatal("downloaded font lost its preview button")
	}
	if err := tt.Click(v.text("native.fontDelete")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	checkGroup(downloaded, "settings.fonts.notDownloaded")
	if !tt.HasText(v.text("settings.fonts.downloadedEmpty")) {
		t.Fatal("deleting the last downloaded font did not empty its section")
	}
	if err := os.WriteFile(filepath.Join(v.fontDirectory, available.ID, "Regular.ttf"), goregular.TTF, 0644); err != nil {
		t.Fatal(err)
	}
	v.reloadReaderFonts()
	tt.Frame()
	checkGroup(available, "settings.fonts.downloaded")
	checkGroup(downloaded, "settings.fonts.notDownloaded")
}

func TestFontListScrollKeepsRefreshAndFeedbackLinkFixed(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.5} {
			t.Run(fmt.Sprintf("%s/%g", language, zoom), func(t *testing.T) {
				v := &runtimeView{settings: store.DefaultSettings()}
				v.settings.Language = language
				for i := range 14 {
					v.fonts = append(v.fonts, api.FontDef{ID: fmt.Sprintf("font-%d", i), Name: fmt.Sprintf("Font %02d", i), Files: []api.FontFile{{Format: "ttf", Size: 1 << 20}}})
				}
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetZoom(zoom)
					ui.Column(c).Fill().Children(func() {
						ui.Box(c).FillWidth().Height(48).Shrink(0)
						childWindowContent(c, "settings.fonts.title", v.fontLibraryControls)
					})
				}, 520, 420)
				refresh, refreshOK := tt.AccessByRole(ui.RoleButton, v.text("settings.fonts.refresh"))
				link, linkOK := tt.AccessByRole(ui.RoleLink, v.text("settings.fonts.missingFontLink"))
				list, listOK := tt.AccessByRole(ui.RoleScroll, v.text("settings.fonts.title"))
				if !refreshOK || !linkOK || !listOK || list.Bounds.H <= 0 {
					t.Fatal("font library has no bounded list or fixed controls")
				}
				if refresh.Bounds.Y+refresh.Bounds.H > list.Bounds.Y || link.Bounds.Y < list.Bounds.Y+list.Bounds.H {
					t.Fatal("font list overlaps the fixed controls")
				}
				tt.Scroll(list.Bounds.X+list.Bounds.W/2, list.Bounds.Y+list.Bounds.H/2, 0, 3000)
				tt.Frame()
				last, ok := tt.AccessByRole(ui.RoleText, v.fonts[len(v.fonts)-1].Name)
				if !ok || last.Bounds.Y < list.Bounds.Y || last.Bounds.Y+last.Bounds.H > list.Bounds.Y+list.Bounds.H {
					t.Fatal("last font cannot be reached by scrolling the list")
				}
				afterRefresh, _ := tt.AccessByRole(ui.RoleButton, v.text("settings.fonts.refresh"))
				afterLink, _ := tt.AccessByRole(ui.RoleLink, v.text("settings.fonts.missingFontLink"))
				if afterRefresh.Bounds != refresh.Bounds || afterLink.Bounds != link.Bounds {
					t.Fatal("scrolling fonts moved refresh or the feedback link")
				}
			})
		}
	}
}

func TestFontFeedbackOnlyAppearsInFontWindow(t *testing.T) {
	v := &runtimeView{settings: store.DefaultSettings()}
	v.showMessage("feed.add.added", nil)
	shell := ui.NewTester(v.renderFeedback, 1040, 720)
	fonts := ui.NewTester(v.renderFontFeedback, 680, 600)
	for _, message := range []struct {
		key        string
		parameters map[string]string
	}{
		{"native.fontCount", map[string]string{"count": "3"}},
		{"native.installedFont", map[string]string{"name": "Test Font"}},
	} {
		v.showFontMessage(message.key, message.parameters)
		shell.Frame()
		fonts.Frame()
		text := v.fontStatusText()
		if _, ok := fonts.AccessByRole(ui.RoleStatus, text); !ok {
			t.Fatal("font window did not display its feedback")
		}
		if shell.HasText(text) || v.feedback.key != "feed.add.added" || !shell.HasText(v.text("feed.add.added")) {
			t.Fatal("font feedback appeared in the main window or overwrote its result")
		}
	}
	v.fontError = "font download failed"
	shell.Frame()
	fonts.Frame()
	if _, ok := fonts.AccessByRole(ui.RoleAlert, v.fontError); !ok || shell.HasText(v.fontError) {
		t.Fatal("font error was not confined to the font window")
	}
}

func TestFontPreviewLoadsBeforeOpeningAndRejectsClosedWindowResult(t *testing.T) {
	var preview bytes.Buffer
	picture := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for i := 0; i < len(picture.Pix); i += 4 {
		copy(picture.Pix[i:i+4], []byte{80, 120, 160, 255})
	}
	if err := png.Encode(&preview, picture); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name         string
		data         []byte
		close        bool
		dismissCount bool
	}{
		{"success", preview.Bytes(), false, false},
		{"success after count dismissed", preview.Bytes(), false, true},
		{"decode failure", []byte("invalid image"), false, false},
		{"closed before queued success", preview.Bytes(), true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			v, _ := actionFixture(t)
			v.requests.Close()
			queue := make(chan func(), 4)
			v.requests = clipruntime.NewReaderRequests(context.Background(), v.services, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, apply func()) error {
				queue <- apply
				return nil
			}})
			t.Cleanup(v.requests.Close)
			next := func() func() {
				t.Helper()
				select {
				case apply := <-queue:
					return apply
				case <-time.After(5 * time.Second):
					t.Fatal("preview result did not enter the UI queue")
					return nil
				}
			}
			font := api.FontDef{ID: "preview-test", Name: "Preview font", Preview: "preview.png"}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/catalog" {
					_ = json.NewEncoder(w).Encode(api.FontCatalog{Version: 1, Fonts: []api.FontDef{font}})
					return
				}
				_, _ = w.Write(test.data)
			}))
			defer server.Close()
			client := server.Client()
			v.services.Business.Fonts = api.NewFontServiceWithPlatform(fetcher.NewClient(fetcher.WithHTTPClient(client)), client, api.FontPlatform{Directory: filepath.Join(filepath.Dir(v.services.Store.Path()), "fonts")})
			api.ConfigureFontSources(v.services.Business.Fonts, server.URL+"/catalog", server.URL+"/")
			v.fonts = []api.FontDef{font}
			v.showFontMessage("native.fontCount", map[string]string{"count": "1"})
			countMessage := v.fontStatusText()
			opened := 0
			v.showFontPreviewWindow = func() {
				if v.fontPreviewBusy || v.fontPreview == nil {
					t.Fatal("preview window opened before image finished decoding")
				}
				opened++
			}
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Children(func() { v.fontLibraryControls(c) })
				v.renderFontFeedback(c)
			}, 680, 600)
			if !tt.HasText(countMessage) {
				t.Fatal("catalog count toast is missing before preview")
			}
			if test.dismissCount {
				tt.Advance(5 * time.Second)
				if tt.HasText(countMessage) {
					t.Fatal("catalog count toast did not dismiss")
				}
			}
			if err := tt.Click(v.text("settings.fonts.preview")); err != nil {
				t.Fatal(err)
			}
			button, ok := tt.AccessByRole(ui.RoleButton, v.text("settings.fonts.preview"))
			if !ok || !button.Busy || !button.Disabled || opened != 0 || v.fontPreview != nil {
				t.Fatal("pending preview should only mark its button busy")
			}
			if tt.HasText(v.text("native.loading")) {
				t.Fatal("preview displayed loading text outside its button")
			}
			tt.Advance(150 * time.Millisecond)
			if tt.HasText(countMessage) {
				t.Fatal("preview displayed or replayed the catalog count toast")
			}
			apply := next()
			if test.close {
				v.closeFontLibrary()
			}
			apply()
			tt.Frame()
			button, _ = tt.AccessByRole(ui.RoleButton, v.text("settings.fonts.preview"))
			if button.Busy || button.Disabled {
				t.Fatal("preview button remained busy after completion or cancellation")
			}
			if tt.HasText(countMessage) {
				t.Fatal("preview completion replayed the catalog count toast")
			}
			switch test.name {
			case "success", "success after count dismissed":
				if opened != 1 || v.fontPreviewImageID != font.ID {
					t.Fatal("decoded image did not open the preview window")
				}
				imageView := ui.NewTester(func(c *ui.Context) {
					ui.Column(c).Fill().Children(func() {
						ui.Box(c).FillWidth().Height(48).Shrink(0)
						childWindowContent(c, "settings.fonts.preview", v.fontPreviewFields)
					})
				}, 680, 500)
				shown, ok := imageView.AccessByRole(ui.RoleImage, font.ID)
				if !ok || shown.Bounds.Y < 48 || shown.Bounds.Y+shown.Bounds.H > 500 {
					t.Fatal("preview image overlaps the title bar or extends beyond the window")
				}
			case "decode failure":
				if opened != 0 || v.fontPreviewError == "" {
					t.Fatal("failed preview opened a window or hid its error")
				}
				if _, ok := tt.AccessByRole(ui.RoleAlert, v.text("settings.fonts.previewFailed")); !ok {
					t.Fatal("preview failure did not show an error toast")
				}
				if err := tt.Click(v.text("settings.fonts.preview")); err != nil {
					t.Fatal(err)
				}
				if !v.fontPreviewBusy || v.fontPreviewError != "" {
					t.Fatal("preview button did not retry and clear its old error")
				}
				next()()
			case "closed before queued success":
				if opened != 0 || v.fontPreview != nil || v.fontPreviewError != "" {
					t.Fatal("closed font library accepted a stale preview")
				}
			}
		})
	}
}

// fontLibraryGlassTester renders the font library dialog on the light theme so
// each action button's pixels can be compared across appearance modes.
func fontLibraryGlassTester(t *testing.T, v *runtimeView, reduce bool) *ui.Tester {
	t.Helper()
	theme := shellTheme("light", false)
	return ui.NewTesterWith(func(c *ui.Context) {
		c.SetTheme(&theme)
		ui.Box(c).Fill().Background(theme.Background).Children(func() { v.fontLibraryControls(c) })
	}, 680, 1000, ui.TesterOptions{Preferences: ui.Preferences{ReduceTransparency: reduce, TextScale: 1}})
}

// TestFontLibraryControlsAdoptGlass checks that every button in the font
// library dialog — refresh, preview, download, apply, open folder and delete —
// follows the appearance preference: glass when it is on, the theme's solid
// button when it is off or Reduce Transparency is requested.
func TestFontLibraryControlsAdoptGlass(t *testing.T) {
	v, _ := actionFixture(t)
	v.settings.Language, v.settings.Theme = "en", "light"
	v.fontDirectory = filepath.Join(filepath.Dir(v.services.Store.Path()), "fonts")
	installed := api.FontDef{ID: "installed-font", Name: "Installed Font", Preview: "preview.png", License: "SIL OFL 1.1"}
	available := api.FontDef{ID: "available-font", Name: "Available Font", Preview: "preview.png", Files: []api.FontFile{{Format: "ttf", Size: 1 << 20}}}
	v.fonts = []api.FontDef{installed, available}
	if err := os.MkdirAll(filepath.Join(v.fontDirectory, installed.ID), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v.fontDirectory, installed.ID, "Regular.ttf"), goregular.TTF, 0644); err != nil {
		t.Fatal(err)
	}
	v.reloadReaderFonts()
	v.settings.LiquidGlass = true
	glass, reduced := fontLibraryGlassTester(t, v, false), fontLibraryGlassTester(t, v, true)
	v.settings.LiquidGlass = false
	solid := fontLibraryGlassTester(t, v, false)
	for _, probe := range []settingsGlassProbe{
		{ui.RoleButton, "settings.fonts.refresh"},
		{ui.RoleButton, "settings.fonts.preview"},
		{ui.RoleButton, "settings.fonts.download"},
		{ui.RoleButton, "native.fontApply"},
		{ui.RoleButton, "settings.fonts.openDir"},
		{ui.RoleButton, "native.fontDelete"},
	} {
		assertSettingsGlassControl(t, v, glass, solid, reduced, probe, true)
	}
}

func TestFontLibraryLinksOpenOnceAndExposeBrowserFailure(t *testing.T) {
	v, _ := actionFixture(t)
	v.settings.Language = "zh"
	font := api.FontDef{ID: "font-test", Name: "Font", License: "SIL OFL 1.1", LicenseFile: "font-test/OFL.txt"}
	v.fonts = []api.FontDef{font}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { v.fontLibraryControls(c) })
		v.renderFontFeedback(c)
	}, 680, 600)
	for _, link := range []struct{ label, url string }{
		{font.License, "https://github.com/clip-rss/clip-font/blob/main/" + font.LicenseFile},
		{v.text("settings.fonts.missingFontLink"), "https://github.com/clip-rss/clip-font/issues"},
	} {
		if _, ok := tt.AccessByRole(ui.RoleLink, link.label); !ok {
			t.Fatalf("%q is not a link", link.label)
		}
		before := len(tt.OpenedURLs())
		if err := tt.Click(link.label); err != nil {
			t.Fatal(err)
		}
		opened := tt.OpenedURLs()
		if len(opened) != before+1 || opened[before] != link.url {
			t.Fatalf("link did not open exactly once: %v", opened)
		}
	}
	tt.FailOpenURL(errors.New("browser unavailable"))
	if err := tt.Click(font.License); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.AccessByRole(ui.RoleAlert, "browser unavailable"); !ok {
		t.Fatal("browser failure did not show an error toast")
	}
}

func TestNativeFontLibraryReviewImages(t *testing.T) {
	directory := os.Getenv("CLIP_SETTINGS_REVIEW_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_SETTINGS_REVIEW_IMAGES to render font library images")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	v, _ := actionFixture(t)
	v.fonts = []api.FontDef{
		{ID: "lxgw-wenkai", Name: "霞鹜文楷", License: "SIL OFL 1.1", LicenseFile: "lxgw-wenkai/OFL.txt", Preview: "preview.png", Files: []api.FontFile{{Format: "ttf", Size: 30 << 20}, {Format: "ttf", Size: 32 << 20}}},
		{ID: "source-han-serif", Name: "思源宋体", License: "SIL OFL 1.1", LicenseFile: "source-han-serif/OFL.txt", Preview: "preview.png", Files: []api.FontFile{{Format: "otf", Size: 24 << 20}, {Format: "otf", Size: 28 << 20}}},
	}
	v.fontDirectory = filepath.Join(filepath.Dir(v.services.Store.Path()), "fonts")
	installedDirectory := filepath.Join(v.fontDirectory, v.fonts[0].ID)
	if err := os.MkdirAll(installedDirectory, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(installedDirectory, "Regular.ttf"), goregular.TTF, 0644); err != nil {
		t.Fatal(err)
	}
	v.reloadReaderFonts()
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, themeName := range []string{"light", "dark"} {
			v.settings.Language, v.settings.Theme = language, themeName
			v.fontPreviewBusy, v.fontPreviewID = true, v.fonts[0].ID
			tt := ui.NewTester(func(c *ui.Context) {
				theme := shellTheme(themeName, false)
				c.SetTheme(&theme)
				ui.Column(c).Fill().Background(theme.Background).Children(func() {
					ui.Row(c).FillWidth().Height(48).Padding(8, 16).Background(theme.Surface).Children(func() { ui.Text(c, v.text("settings.fonts.title")) })
					childWindowContent(c, "settings.fonts.title", v.fontLibraryControls)
				})
			}, 680, 600)
			file, err := os.Create(filepath.Join(directory, language+"-"+themeName+"-fonts.png"))
			if err != nil {
				t.Fatal(err)
			}
			encodeErr, closeErr := png.Encode(file, tt.Image()), file.Close()
			if encodeErr != nil || closeErr != nil {
				t.Fatalf("font library image: %v %v", encodeErr, closeErr)
			}
		}
	}
}
