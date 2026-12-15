package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestChildWindowOptionsUseCompactTitleBar(t *testing.T) {
	for _, titleKey := range []string{"toolbar.settings", "settings.fonts.title", "settings.fonts.preview", "native.updateTitle", "native.remoteOPMLTitle"} {
		t.Run(titleKey, func(t *testing.T) {
			options := childWindowOptions(titleKey)
			if options.TitleBarStyle != mygo.TitleBarHidden || options.TitleBarHeight != 0 {
				t.Fatalf("title bar = %q with height override %d, want %q with no override", options.TitleBarStyle, options.TitleBarHeight, mygo.TitleBarHidden)
			}
		})
	}
}

func TestChildWindowTitleBarFollowsNativeHeight(t *testing.T) {
	const width = 600
	for _, test := range []struct {
		name   string
		bar    ui.TitleBar
		height float32
	}{
		{name: "left controls", bar: ui.TitleBar{Height: 28, Left: 72, Bottom: 22}, height: 28},
		{name: "right controls", bar: ui.TitleBar{Height: 32, Right: 138, Bottom: 32}, height: 32},
		{name: "taller desktop header", bar: ui.TitleBar{Height: 40, Right: 92, Bottom: 40}, height: 40},
		{name: "no native metrics", height: 32},
	} {
		t.Run(test.name, func(t *testing.T) {
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Children(func() {
					childWindowTitleBar(c, "Window title")
					ui.Text(c, "Window content")
				})
			}, width, 400)
			tt.SetTitleBar(test.bar)
			body, found := tt.Find("Window content")
			if !found || body.Y != test.height {
				t.Fatalf("content starts at %v, want %v (found=%t)", body.Y, test.height, found)
			}
			title, found := tt.Find("Window title")
			if !found || title.X < test.bar.Left || title.X+title.W > width-test.bar.Right || title.Y < 0 || title.Y+title.H > body.Y {
				t.Fatalf("title does not fit between the window controls: %+v (found=%t)", title, found)
			}
		})
	}
}

// The title is window chrome, not a headline: it takes the theme's text size
// and the system font like every other label instead of its own 16 DIP
// semibold treatment.
func TestChildWindowTitleUsesDefaultTextStyle(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			childWindowTitleBar(c, "Window title")
			ui.Text(c, "Default body")
		})
	}, 600, 400)
	title, found := tt.Find("Window title")
	if !found {
		t.Fatal("title missing")
	}
	body, found := tt.Find("Default body")
	if !found {
		t.Fatal("body missing")
	}
	if title.H != body.H {
		t.Fatalf("title height %v differs from default text height %v", title.H, body.H)
	}
}

func TestSettingsAndFontEntryRouteToNativeChildren(t *testing.T) {
	v := &runtimeView{settings: store.DefaultSettings()}
	settings, fonts := 0, 0
	v.showSettingsWindow = func() { settings++ }
	v.showFontWindow = func() { fonts++ }
	tt := ui.NewTester(func(c *ui.Context) { v.shell(c, func() {}) }, 1200, 800)
	if err := tt.Click(v.text("toolbar.settings")); err != nil {
		t.Fatal(err)
	}
	if settings != 1 || v.interactions.settingsOpen || tt.HasText(v.text("settings.general.language")) {
		t.Fatal("settings entry rendered an overlay instead of routing to child")
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	if settings != 2 {
		t.Fatal("settings shortcut did not activate child")
	}
	v.interactions.managementOpen = true
	fontsView := ui.NewTester(v.managementControls, 600, 400)
	if err := fontsView.Click(v.text("settings.fonts.title")); err != nil {
		t.Fatal(err)
	}
	if fonts != 1 || v.fontLoading {
		t.Fatal("font entry did not open child independently of catalog request")
	}
}

func TestNativeChildWindowsSmoke(t *testing.T) {
	binary := os.Getenv("CLIP_NATIVE_SMOKE_BINARY")
	if binary == "" {
		t.Skip("set CLIP_NATIVE_SMOKE_BINARY to test actual child windows")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, binary, "-data-dir", dir, "-smoke-children").CombinedOutput()
	if err != nil {
		t.Fatalf("child windows: %v\n%s", err, output)
	}
	files, err := filepath.Glob(filepath.Join(dir, "logs", "*"))
	if err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		logs.Write(data)
	}
	for _, key := range []string{"toolbar.settings", "settings.fonts.title"} {
		for _, want := range []string{"native child ready: " + key + " parent=true", "native child view built: " + key, "native child activated: " + key} {
			if strings.Count(logs.String(), want) != 1 {
				t.Fatalf("expected once: %q\n%s", want, logs.String())
			}
		}
	}
}

func TestFontChildFeedbackIsIndependentOfShell(t *testing.T) {
	v := &runtimeView{settings: store.DefaultSettings()}
	v.showMessage("article.searchResult", map[string]string{"count": "604"})
	if v.fontStatusText() != "" {
		t.Fatal("font child displayed search feedback")
	}
	v.showFontMessage("native.fontCount", map[string]string{"count": "3"})
	fontMessage := v.fontStatusText()
	v.showMessage("article.searchResult", map[string]string{"count": "604"})
	if fontMessage == "" || v.fontStatusText() != fontMessage {
		t.Fatal("shell feedback overwrote font feedback")
	}
	v.status = "unrelated shell error"
	if v.fontStatusText() != fontMessage {
		t.Fatal("font child displayed shell error")
	}
	v.fontError = "font request failed"
	if v.fontStatusText() != v.fontError {
		t.Fatal("font child hid request failure")
	}
}
