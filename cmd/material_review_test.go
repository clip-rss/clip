package main

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// Opt-in visual probe puts the shared material over high-contrast edges so
// reviewers can distinguish refraction from an ordinary translucent fill.
func TestReaderGlassReviewImages(t *testing.T) {
	directory := os.Getenv("CLIP_NATIVE_REVIEW_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_NATIVE_REVIEW_IMAGES to render the glass material probe")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"light", "dark"} {
		tt := ui.NewTester(func(c *ui.Context) {
			theme := shellTheme(name, false)
			c.SetTheme(&theme)
			ui.Box(c).Fill().Background(theme.Background).Children(func() {
				ui.Row(c).Fill().Children(func() {
					for i := 0; i < 16; i++ {
						color := theme.Accent
						if i%2 == 0 {
							color = theme.Background
						}
						ui.Box(c).Width(40).FillHeight().Background(color)
					}
				})
				ui.Row(c).Absolute().Left(80).Top(100).Width(480).Height(64).Radius(20).Material(readerGlass()).Center().Children(func() {
					ui.Text(c, "Clip · 阅读工具栏 / Reading toolbar").FontSize(16)
				})
			})
		}, 640, 280)
		file, err := os.Create(filepath.Join(directory, "glass-refraction-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		encodeErr := png.Encode(file, tt.Image())
		closeErr := file.Close()
		if encodeErr != nil || closeErr != nil {
			t.Fatalf("glass probe: %v %v", encodeErr, closeErr)
		}
	}
}

func TestReaderGlassCandidateReviewImages(t *testing.T) {
	directory := os.Getenv("CLIP_NATIVE_REVIEW_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_NATIVE_REVIEW_IMAGES for glass comparison sheets")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"light", "dark"} {
		for _, reduce := range []bool{false, true} {
			sheet := image.NewRGBA(image.Rect(0, 0, 640, 660))
			for index, candidate := range []string{"Backdrop (no material)", "Regular / frosted material", "Clear / current material"} {
				tt := ui.NewTester(func(c *ui.Context) {
					theme := shellTheme(name, false)
					c.SetTheme(&theme)
					ui.Box(c).Fill().Background(theme.Background).Children(func() {
						ui.Column(c).Fill().Children(func() {
							for y := 0; y < 11; y++ {
								ui.Row(c).Height(20).Children(func() {
									for x := 0; x < 32; x++ {
										color := theme.Background
										if (x+y)%2 == 0 {
											color = theme.Accent
										}
										ui.Box(c).Width(20).Height(20).Background(color)
									}
								})
							}
						})
						ui.Text(c, candidate).Absolute().Left(12).Top(8).Padding(4, 8).Background(theme.Background)
						if index > 0 {
							material := readerGlass()
							if index == 1 {
								material.Style = glass.Regular
							} else {
								material.Style = glass.Clear
							}
							ui.Row(c).Absolute().Left(80).Top(80).Width(480).Height(64).Radius(20).
								Material(material).Center().Children(func() {
								ui.Text(c, "Clip · 阅读工具栏 / Reading toolbar").FontSize(16).TextColor(theme.Text)
							})
						}
					})
				}, 640, 220)
				tt.SetPreferences(ui.Preferences{ReduceTransparency: reduce, TextScale: 1})
				draw.Draw(sheet, image.Rect(0, index*220, 640, (index+1)*220), tt.Image(), image.Point{}, draw.Src)
			}
			suffix := ""
			if reduce {
				suffix = "-reduced-transparency"
			}
			file, err := os.Create(filepath.Join(directory, "glass-candidates-"+name+suffix+".png"))
			if err != nil {
				t.Fatal(err)
			}
			encodeErr := png.Encode(file, sheet)
			closeErr := file.Close()
			if encodeErr != nil || closeErr != nil {
				t.Fatalf("glass candidates: %v %v", encodeErr, closeErr)
			}
		}
	}
}
