package main

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

// Glass controls no longer grow under the pointer: hover changes colors only.
// A press enlarges the button slightly, which this measures on a solid fallback
// face so the sampled extent is deterministic.
func TestGlassButtonOnlyScalesWhilePressed(t *testing.T) {
	v := &runtimeView{settings: store.Settings{Language: "en", LiquidGlass: false}}
	tt := ui.NewTester(func(c *ui.Context) {
		theme := shellTheme("light", false)
		v.applyWindowPreferences(c, &theme)
		ui.Column(c).Fill().Padding(40).Children(func() {
			v.shellGlassPrimaryButton(c, "Glass").Width(160).Height(48)
		})
	}, 360, 200)
	tt.Frame()
	button, ok := tt.AccessByRole(ui.RoleButton, "Glass")
	if !ok {
		t.Fatal("glass button missing")
	}
	background := tt.Image().RGBAAt(4, 4)
	extent := func() (int, int) {
		t.Helper()
		img := tt.Image()
		y := int(button.Bounds.Y + button.Bounds.H/2)
		first, last := -1, -1
		for x := 0; x < img.Bounds().Dx(); x++ {
			if colorDistance(img.RGBAAt(x, y), background) > 24 {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		if first < 0 {
			t.Fatal("button face is not painted")
		}
		return first, last
	}
	centerX, centerY := button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2

	tt.Move(centerX, centerY)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	hoverFirst, hoverLast := extent()

	tt.Press(centerX, centerY)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	pressedFirst, pressedLast := extent()
	tt.Release(centerX, centerY)

	if hoverLast-hoverFirst+1 > int(button.Bounds.W)+6 {
		t.Fatalf("hover enlarged the button: painted %d px, layout %.0f",
			hoverLast-hoverFirst+1, button.Bounds.W)
	}
	if pressedFirst > hoverFirst-2 || pressedLast < hoverLast+2 {
		t.Fatalf("press did not enlarge the button: hover %d..%d, pressed %d..%d",
			hoverFirst, hoverLast, pressedFirst, pressedLast)
	}
}

func colorDistance(a, b color.RGBA) float64 {
	return math.Abs(float64(a.R)-float64(b.R)) +
		math.Abs(float64(a.G)-float64(b.G)) +
		math.Abs(float64(a.B)-float64(b.B))
}
