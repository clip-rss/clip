package main

import (
	"bytes"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func toastImage(t *testing.T, accent, kind string) []byte {
	t.Helper()
	v := &runtimeView{settings: store.Settings{Language: "zh"}}
	tt := ui.NewTester(func(c *ui.Context) {
		theme := shellThemeAccent("light", false, accent)
		v.applyWindowPreferences(c, &theme)
		ui.Column(c).Fill().Children(func() {})
		c.AddToast(ui.Toast{ID: "probe", Title: "可用字体共 3 个", Type: kind, Timeout: -1})
		v.renderToastViewport(c)
	}, 400, 200)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	return append([]byte(nil), tt.Image().Pix...)
}

// The selected theme color must not tint results: a toast looks the same
// whichever accent the user picks.
func TestToastColorsIgnoreThemeAccent(t *testing.T) {
	for _, kind := range []string{"info", "success", "error", "warning"} {
		t.Run(kind, func(t *testing.T) {
			blue := toastImage(t, "blue", kind)
			red := toastImage(t, "red", kind)
			if !bytes.Equal(blue, red) {
				t.Fatal("toast color follows the theme accent")
			}
		})
	}
}

// Kinds still tell apart information, success and failure.
func TestToastKindsKeepDistinctColors(t *testing.T) {
	images := map[string][]byte{}
	for _, kind := range []string{"info", "success", "error"} {
		images[kind] = toastImage(t, "blue", kind)
	}
	if bytes.Equal(images["info"], images["success"]) || bytes.Equal(images["success"], images["error"]) || bytes.Equal(images["info"], images["error"]) {
		t.Fatal("toast kinds paint the same colors")
	}
}
