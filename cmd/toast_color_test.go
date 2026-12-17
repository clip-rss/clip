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

// A floating toast over list/reader content needs a shadow so it reads as
// above the page rather than pasted onto it.
func TestToastCastsShadowBelowItsEdge(t *testing.T) {
	v := &runtimeView{settings: store.Settings{Language: "zh"}}
	const title = "可用字体共 3 个"
	tt := ui.NewTester(func(c *ui.Context) {
		theme := shellThemeAccent("light", false, "blue")
		v.applyWindowPreferences(c, &theme)
		ui.Column(c).Fill().Children(func() {})
		c.AddToast(ui.Toast{ID: "probe", Title: title, Type: "info", Timeout: -1})
		v.renderToastViewport(c)
	}, 400, 300)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	var bounds ui.Rect
	found := false
	for _, node := range tt.AccessAll() {
		if node.Role == ui.RoleStatus && node.Name == title {
			bounds, found = node.Bounds, true
			break
		}
	}
	if !found {
		t.Fatal("toast was not rendered")
	}
	luminance := func(x, y float32) float64 {
		r, g, b, _ := tt.Image().At(int(x), int(y)).RGBA()
		return 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(b>>8)
	}
	x := bounds.X + bounds.W/2
	edge := luminance(x, bounds.Y+bounds.H+8) // just below the toast: the shadow
	bg := luminance(x, 8)                     // empty window background above it
	if edge >= bg-6 {
		t.Fatalf("toast casts no shadow below its edge: edge %.1f, background %.1f", edge, bg)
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
