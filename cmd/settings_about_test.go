package main

import (
	"context"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

const aboutChangelogSample = "## 0.9.0\n\n#### 2026-11-07\n\n### 新增\n- 新增**字体库**\n- 支持 `RSS`\n\n" +
	"### New Features\n1. Download fonts\n2. Read [release notes](https://github.com/clip-rss/clip/releases)\n\n" +
	"```go\nfmt.Println(\"Clip\")\n```\n\n> Keep reading.\n"

// TestAboutPageSettlesInOneFrameWhenEntered guards the flash seen when
// entering About: the page centers its summary in the viewport height, but
// the scroll is keyed by page, so in the frame that first builds About it has
// no bounds of its own. Reading the scroll's height would center on 0, draw
// the summary at the top, and jump it down once the height is measured a
// frame later. The body row around every page keeps its height, so About
// settles in the frame it is entered.
func TestAboutPageSettlesInOneFrameWhenEntered(t *testing.T) {
	v, _ := actionFixture(t)
	v.settingsPage.tab = "general"
	frames := 0
	tt := ui.NewTester(func(c *ui.Context) {
		frames++
		v.nativeSettingsFields(c)
	}, 900, 552)
	tt.Frame()
	frames = 0
	v.settingsPage.tab = "about"
	tt.Frame()
	if frames != 1 {
		t.Fatalf("entering About took %d frames, want 1: the summary would jump once the viewport was measured", frames)
	}
	logo, ok := tt.AccessByRole(ui.RoleImage, "Clip")
	if !ok {
		t.Fatal("app logo missing")
	}
	viewport, _ := tt.AccessByRole(ui.RoleScroll, v.text("settings.tabs.about"))
	copyright, _ := tt.AccessByRole(ui.RoleText, v.text("settings.about.copyright"))
	center := (logo.Bounds.Y + copyright.Bounds.Y + copyright.Bounds.H) / 2
	if math.Abs(float64(center-(viewport.Bounds.Y+viewport.Bounds.H/2))) > 1 {
		t.Fatalf("summary is not centered after one frame: logo=%+v copyright=%+v viewport=%+v", logo.Bounds, copyright.Bounds, viewport.Bounds)
	}
}

func TestAboutContentIsCenteredAndLinksStayOnOneLine(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		t.Run(language, func(t *testing.T) {
			v, _ := actionFixture(t)
			v.settings.Language, v.settingsPage.tab = language, "about"
			v.services.Business.System.AppVersion = "0.9.0"
			tt := ui.NewTester(v.nativeSettingsFields, 900, 552)
			tt.Frame()
			logo, ok := tt.AccessByRole(ui.RoleImage, "Clip")
			if !ok || logo.Bounds.W != 128 || logo.Bounds.H != 128 {
				t.Fatalf("app logo missing: %+v", logo)
			}
			body, _ := tt.AccessByRole(ui.RoleScroll, v.text("settings.tabs.about"))
			copyright, _ := tt.AccessByRole(ui.RoleText, v.text("settings.about.copyright"))
			center := (logo.Bounds.Y + copyright.Bounds.Y + copyright.Bounds.H) / 2
			if math.Abs(float64(center-(body.Bounds.Y+body.Bounds.H/2))) > 1 || math.Abs(float64(logo.Bounds.X+logo.Bounds.W/2-(body.Bounds.X+body.Bounds.W/2))) > 1 {
				t.Fatalf("summary is not centered: logo=%+v copyright=%+v viewport=%+v", logo.Bounds, copyright.Bounds, body.Bounds)
			}
			if !tt.HasText("v0.9.0") || !tt.HasText(v.text("settings.about.desc")) {
				t.Fatal("version or description missing")
			}
			var y float32
			for i, key := range []string{"settings.about.links.sourceCode", "settings.about.links.reportBug", "settings.about.links.license", "native.viewChangelog"} {
				link, ok := tt.AccessByRole(ui.RoleButton, v.text(key))
				if !ok || link.Bounds.X < body.Bounds.X+24 || link.Bounds.X+link.Bounds.W > body.Bounds.X+body.Bounds.W-24 {
					t.Fatalf("link is missing or clipped: %s %+v", key, link)
				}
				if i > 0 && link.Bounds.Y != y {
					t.Fatal("links wrap onto another line")
				}
				y = link.Bounds.Y
				tt.Move(link.Bounds.X+link.Bounds.W/2, link.Bounds.Y+link.Bounds.H/2)
				tt.Frame()
				if got := tt.Cursor(); got != ui.CursorPointer {
					t.Fatalf("%s shows cursor %v, want the link pointer", key, got)
				}
			}
		})
	}
}

func TestChangelogOpensModalAndRendersMarkdown(t *testing.T) {
	v, next := actionFixture(t)
	v.settingsPage.tab = "about"
	v.services.Business.System.AppVersion = "0.9.0"
	v.services.Business.System.NoUpdateFn = func() bool { return true }
	if err := v.services.Store.SaveChangelogCache(store.ChangelogCache{Version: "0.9.0", Markdown: aboutChangelogSample}); err != nil {
		t.Fatal(err)
	}
	settingsClosed := false
	tt := ui.NewTester(func(c *ui.Context) {
		v.nativeSettingsFields(c)
		c.OnWindowShortcut(0, ui.KeyEscape, func() { settingsClosed = true })
	}, 900, 552)
	clickSettingsButton(t, tt, v.text("native.viewChangelog"))
	if !v.settingsPage.changelogOpen || !v.settingsPage.busy || len(tt.OpenedURLs()) != 0 {
		t.Fatal("changelog did not open as a loading modal")
	}
	next()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if _, ok := tt.AccessByRole(ui.RoleDialog, ""); !ok {
		t.Fatal("changelog modal missing")
	}
	for _, text := range []string{"0.9.0", "2026-11-07", "新增", "新增字体库", "支持 RSS", "Download fonts", "Keep reading."} {
		if !tt.HasText(text) {
			t.Fatalf("rendered changelog missing %q: %q", text, tt.Texts())
		}
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "##") || strings.Contains(text, "**字体库**") || strings.Contains(text, "```") {
			t.Fatalf("raw Markdown is visible: %q", text)
		}
	}
	if err := tt.Click("release notes"); err != nil {
		t.Fatal(err)
	}
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != "https://github.com/clip-rss/clip/releases" {
		t.Fatalf("wrong link target: %v", urls)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(200 * time.Millisecond)
	if v.settingsPage.changelogOpen || settingsClosed {
		t.Fatal("Escape did not close only the changelog modal")
	}
	tt.Key(0, ui.KeyEscape)
	if !settingsClosed {
		t.Fatal("settings Escape shortcut did not resume")
	}
}

func TestClosingChangelogRejectsQueuedResult(t *testing.T) {
	v, _ := actionFixture(t)
	v.requests.Close()
	queue := make(chan func(), 1)
	v.requests = clipruntime.NewReaderRequests(context.Background(), v.services, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, apply func()) error {
		queue <- apply
		return nil
	}})
	t.Cleanup(v.requests.Close)
	v.settingsPage.tab = "about"
	v.openChangelog()
	var apply func()
	select {
	case apply = <-queue:
	case <-time.After(5 * time.Second):
		t.Fatal("changelog result did not enter the UI queue")
	}
	v.closeChangelog()
	apply()
	if v.settingsPage.changelogOpen || v.settingsPage.busy || v.settingsPage.changelog != "" || v.settingsPage.changelogError || v.settingsPage.error != "" {
		t.Fatal("closed changelog accepted a stale result")
	}
}

func TestChangelogFailureCanRetry(t *testing.T) {
	v, next := actionFixture(t)
	v.settingsPage.tab = "about"
	tt := ui.NewTester(v.nativeSettingsFields, 900, 552)
	clickSettingsButton(t, tt, v.text("native.viewChangelog"))
	next()
	tt.Frame()
	if !v.settingsPage.changelogError || !tt.HasText(v.text("settings.about.changelogError")) {
		t.Fatal("changelog failure has no readable state")
	}
	v.services.Business.System.NoUpdateFn = func() bool { return true }
	if err := v.services.Store.SaveChangelogCache(store.ChangelogCache{Markdown: aboutChangelogSample}); err != nil {
		t.Fatal(err)
	}
	clickSettingsButton(t, tt, v.text("native.retry"))
	next()
	tt.Frame()
	if v.settingsPage.changelogError || !tt.HasText("新增字体库") {
		t.Fatal("retry did not display the fetched changelog")
	}
}

func TestNativeAboutReviewImages(t *testing.T) {
	directory := os.Getenv("CLIP_ABOUT_REVIEW_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_ABOUT_REVIEW_IMAGES to render about page images")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	v, _ := actionFixture(t)
	v.services.Business.System.AppVersion = "0.9.0"
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, theme := range []string{"light", "dark"} {
			v.settings.Language, v.settings.Theme, v.settingsPage.tab = language, theme, "about"
			tt := ui.NewTester(func(c *ui.Context) {
				colors := shellTheme(theme, false)
				v.applyWindowPreferences(c, &colors)
				ui.Column(c).Fill().Background(colors.Background).Children(func() { v.nativeSettingsFields(c) })
			}, 900, 552)
			for _, page := range []string{"about", "changelog"} {
				v.settingsPage.changelogOpen = page == "changelog"
				v.settingsPage.changelog = aboutChangelogSample
				tt.Frame()
				tt.Advance(200 * time.Millisecond)
				file, err := os.Create(filepath.Join(directory, fmt.Sprintf("%s-%s-%s.png", language, theme, page)))
				if err != nil {
					t.Fatal(err)
				}
				encodeErr, closeErr := png.Encode(file, tt.Image()), file.Close()
				if encodeErr != nil || closeErr != nil {
					t.Fatalf("save image: %v/%v", encodeErr, closeErr)
				}
			}
			v.closeChangelog()
		}
	}
}
