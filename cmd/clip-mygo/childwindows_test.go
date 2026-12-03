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
	"github.com/egoist/mygo/ui"
)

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
