package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestReaderToolbarFixedBackdropAndControls(t *testing.T) {
	for _, name := range []string{"light", "dark"} {
		for _, width := range []int{360, 900} {
			for _, focus := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%d/focus=%t", name, width, focus), func(t *testing.T) {
					v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{
						ID: 1, Title: "A floating reading toolbar", URL: "https://example.test/article",
						Content: `<img src="/cover.png" alt="Backdrop image">` + strings.Repeat("<p>Scrolling article content</p>", 30),
					}}
					v.settings.Language, v.settings.Theme = "en", name
					v.interactions.focusMode = focus
					v.prepareReader()
					// Keep the probe offline and give the glass a distinct colored
					// backdrop to distinguish real sampling from a translucent fill.
					picture := image.NewRGBA(image.Rect(0, 0, 640, 320))
					for y := range 320 {
						for x := range 640 {
							picture.SetRGBA(x, y, color.RGBA{R: 30, G: 90, B: 220, A: 255})
						}
					}
					v.media = newReaderMedia(nil)
					t.Cleanup(v.media.close)
					v.media.entries["body/0"] = &readerMediaEntry{image: ui.NewBitmap(picture), width: 640, height: 320}
					var context *ui.Context
					tt := ui.NewTester(func(c *ui.Context) { context = c; v.readerPane(c) }, width, 600)
					bar, ok := tt.AccessByRole(ui.RoleToolbar, v.text("native.readerActions"))
					if !ok || bar.Bounds.Y != 0 || bar.Bounds.H != readerToolbarHeight || bar.Bounds.W != float32(width) {
						t.Fatalf("toolbar does not fill the top of the reader: %+v", bar)
					}
					settings, ok := tt.AccessByRole(ui.RoleButton, v.text("reader.settings.title"))
					if !ok {
						t.Fatal("reader settings button missing")
					}
					capture := func(state string) {
						directory := os.Getenv("CLIP_NATIVE_READER_IMAGES")
						if directory == "" || width != 900 {
							return
						}
						if err := os.MkdirAll(directory, 0755); err != nil {
							t.Fatal(err)
						}
						prefix := "floating-toolbar-"
						if focus {
							prefix = "focus-toolbar-"
						}
						file, err := os.Create(filepath.Join(directory, prefix+name+"-"+state+".png"))
						if err != nil {
							t.Fatal(err)
						}
						encodeErr, closeErr := png.Encode(file, tt.Image()), file.Close()
						if encodeErr != nil || closeErr != nil {
							t.Fatal(encodeErr, closeErr)
						}
					}
					capture("start")
					before := tt.Image().RGBAAt(width/2, 44)
					imageBounds := v.reader.handles["body/0"].Bounds(context)
					tt.Scroll(float32(width/2), 300, 0, imageBounds.Y-8)
					after := tt.Image().RGBAAt(width/2, 44)
					if before == after || int(after.B)-int(after.R) < 20 {
						t.Fatalf("article image is not sampled through the fixed glass: %v -> %v", before, after)
					}
					capture("scrolled")
					fixed, _ := tt.AccessByRole(ui.RoleToolbar, v.text("native.readerActions"))
					control, _ := tt.AccessByRole(ui.RoleButton, v.text("reader.settings.title"))
					if fixed.Bounds != bar.Bounds || control.Bounds != settings.Bounds || v.readerScroll.Y <= 0 {
						t.Fatalf("toolbar or controls moved with article: %+v / %+v", fixed, control)
					}
					if err := tt.Click(v.text("reader.settings.title")); err != nil || !v.typographyOpen {
						t.Fatalf("fixed toolbar lost its click target: %v", err)
					}
					capture("settings")
					tt.Key(0, ui.KeyEscape)
					tt.SetSize(width, 560)
					for _, mode := range []string{"solid", "reduced-transparency", "high-contrast"} {
						v.settings.LiquidGlass = mode != "solid"
						tt.SetPreferences(ui.Preferences{ReduceTransparency: mode == "reduced-transparency", HighContrast: mode == "high-contrast", TextScale: 1})
						tt.Frame()
						fixed, _ = tt.AccessByRole(ui.RoleToolbar, v.text("native.readerActions"))
						if fixed.Bounds != bar.Bounds {
							t.Fatalf("appearance change moved the fixed toolbar: %+v", fixed)
						}
						// Sample the toolbar's bare right edge: the control group's
						// shadow moves with the toolbar height, so the centre can
						// land on it at narrow widths.
						pixel := tt.Image().RGBAAt(width-20, 44)
						theme := shellTheme(name, false)
						if pixel.R != theme.Surface.R || pixel.G != theme.Surface.G || pixel.B != theme.Surface.B || pixel.A != 255 {
							t.Fatalf("%s toolbar is not opaque: %+v", mode, pixel)
						}
						capture(mode)
					}
				})
			}
		}
	}
}

func TestReaderToolbarRefractsBackdropAtBottomEdge(t *testing.T) {
	view := &runtimeView{settings: store.DefaultSettings()}
	theme := shellTheme("dark", false)
	const width = 720
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(&theme)
		ui.Box(c).Fill().Background(theme.Background).Children(func() {
			ui.Box(c).Absolute().Top(14).Left(0).Right(0).Height(14).Background(ui.RGB(20, 85, 235))
			view.readerToolbar(c).Absolute().Top(0).Left(0).Right(0)
		})
	}, width, 96)
	frame := tt.Image()
	blue := 0
	for row := int(readerToolbarHeight) - 5; row < int(readerToolbarHeight); row++ {
		pixel := frame.RGBAAt(width-40, row)
		blue = max(blue, int(pixel.B)-int(pixel.R))
	}
	if blue < 75 {
		t.Fatalf("toolbar's bottom edge did not refract the blue stripe: blue-red=%d", blue)
	}
}

func TestReaderToolbarSharesGlassAcrossAllActions(t *testing.T) {
	view := &runtimeView{settings: store.Settings{Language: "en", LiquidGlass: true},
		selected: &store.Item{ID: 1, Title: "Article"}}
	view.readerWidth = 720
	view.query = "Article"
	theme := shellThemeAccent("dark", false, "red")
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(&theme)
		ui.Column(c).Fill().Background(theme.Background).Children(func() { view.readerToolbar(c) })
	}, 720, 64)
	first, ok := tt.AccessByRole(ui.RoleButton, view.text("reader.toolbar.markRead"))
	if !ok || first.Bounds.X < 16 || first.Bounds.X > 17 {
		t.Fatalf("reader toolbar group is not aligned to the left inset: %+v", first.Bounds)
	}
	var controls []ui.Rect
	for _, key := range []string{"toolbar.focusMode", "toolbar.settings", "native.search"} {
		node, ok := tt.AccessByRole(ui.RoleButton, view.text(key))
		if !ok {
			t.Fatalf("reader toolbar missing %s", key)
		}
		controls = append(controls, node.Bounds)
	}
	before := tt.Image()
	for index := 1; index < len(controls); index++ {
		prev, next := controls[index-1], controls[index]
		gap := next.X - (prev.X + prev.W)
		if gap != readerToolbarButtonGap || prev.Y != next.Y {
			t.Fatalf("reader controls do not share one strip: %+v and %+v", prev, next)
		}
		x := int(next.X - gap/2)
		y := int(next.Y + next.H/2)
		if before.RGBAAt(x, y) == before.RGBAAt(before.Bounds().Max.X-24, y) {
			t.Fatal("the gap between actions shows bare toolbar instead of their shared glass")
		}
	}
	theme = shellThemeAccent("dark", false, "teal")
	tt.Frame()
	after := tt.Image()
	if before.Bounds() != after.Bounds() || !bytes.Equal(before.Pix, after.Pix) {
		t.Fatal("reader toolbar rendering changed with the theme accent")
	}
	view.selected = nil
	tt.Frame()
	settings, ok := tt.AccessByRole(ui.RoleButton, view.text("toolbar.settings"))
	if !ok || settings.Bounds.X != first.Bounds.X {
		t.Fatalf("empty reader toolbar group is not aligned to the left inset: %+v", settings.Bounds)
	}
}

// The filled star reads as a saved state, so it must follow the theme accent
// rather than the neutral toolbar foreground.
func TestReaderToolbarStarredStarFollowsAccent(t *testing.T) {
	view := &runtimeView{settings: store.Settings{Language: "en"}, selected: &store.Item{ID: 1, Title: "Article", IsStarred: true}}
	view.readerWidth = 720
	theme := shellThemeAccent("light", false, "red")
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(&theme)
		ui.Column(c).Fill().Background(theme.Background).Children(func() { view.readerToolbar(c) })
	}, 720, 64)
	star, ok := tt.AccessByRole(ui.RoleButton, view.text("reader.toolbar.unstar"))
	if !ok {
		t.Fatal("starred reader toolbar is missing its star button")
	}
	before := tt.Image()
	theme = shellThemeAccent("light", false, "teal")
	tt.Frame()
	after := tt.Image()
	for y := int(star.Bounds.Y); y < int(star.Bounds.Y+star.Bounds.H); y++ {
		for x := int(star.Bounds.X); x < int(star.Bounds.X+star.Bounds.W); x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				return
			}
		}
	}
	t.Fatal("starred reader-toolbar star does not follow the theme accent")
}

func TestReaderSettingsUpdateBadgeAndMotion(t *testing.T) {
	for _, test := range []struct {
		name            string
		profile, system bool
	}{
		{name: "spinning"},
		{name: "profile reduces motion", profile: true},
		{name: "system reduces motion", system: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			view := &runtimeView{settings: store.Settings{Language: "en", ReduceMotion: test.profile}, readerWidth: 480, updater: &nativeUpdateController{}}
			theme := shellTheme("light", false)
			opened := 0
			builds := 0
			view.showSettingsWindow = func() { opened++ }
			tt := ui.NewTester(func(c *ui.Context) {
				builds++
				view.applyWindowPreferences(c, &theme)
				view.readerToolbar(c)
			}, 480, 64)
			tt.SetPreferences(ui.Preferences{ReduceMotion: test.system, TextScale: 1})
			label := view.text("toolbar.settings")
			settings, ok := tt.AccessByRole(ui.RoleButton, label)
			if !ok {
				t.Fatal("missing settings button")
			}
			badgeX, badgeY := int(settings.Bounds.X+settings.Bounds.W-7), int(settings.Bounds.Y+6)
			red := color.RGBA{R: theme.Danger.R, G: theme.Danger.G, B: theme.Danger.B, A: 255}
			if tt.Image().RGBAAt(badgeX, badgeY) == red {
				t.Fatal("settings showed an update badge before an update was found")
			}
			view.updater.updateAvailable = true
			tt.Frame()
			before := tt.Image()
			if before.RGBAAt(badgeX, badgeY) != red {
				t.Fatal("update badge is missing from the settings button's upper-right corner")
			}
			beforeAdvance := builds
			tt.Advance(350 * time.Millisecond)
			if builds != beforeAdvance {
				t.Fatalf("settings icon animation rebuilt the view %d times", builds-beforeAdvance)
			}
			after := tt.Image()
			if after.RGBAAt(badgeX, badgeY) != red {
				t.Fatal("the badge moved with the icon")
			}
			if changed := !bytes.Equal(before.Pix, after.Pix); changed != (!test.profile && !test.system) {
				t.Fatalf("icon motion does not match preferences: rendered change=%t", changed)
			}
			if err := tt.Click(label); err != nil || opened != 1 {
				t.Fatalf("badged settings button did not open settings: %v", err)
			}
		})
	}
}

func TestReaderToolbarGroupFitsCompactWidths(t *testing.T) {
	for _, test := range []struct {
		width            int
		settings, search bool
	}{
		{width: 110, settings: true},
		{width: 140},
		{width: 160, search: true},
		{width: 190, settings: true, search: true},
	} {
		t.Run(fmt.Sprint(test.width), func(t *testing.T) {
			view := &runtimeView{settings: store.Settings{Language: "en", LiquidGlass: true},
				selected: &store.Item{ID: 1, Title: "Article"}}
			tt := ui.NewTester(func(c *ui.Context) { view.readerToolbar(c) }, test.width, 160)
			for _, control := range []struct {
				key  string
				role ui.Role
				show bool
			}{
				{"native.readerActions", ui.RoleMenuButton, true},
				{"toolbar.settings", ui.RoleButton, test.settings},
				{"native.search", ui.RoleButton, test.search},
			} {
				node, found := tt.AccessByRole(control.role, view.text(control.key))
				if found != control.show || found && node.Bounds.X+node.Bounds.W > float32(test.width)-10 {
					t.Errorf("%s visible=%t, want %t within the toolbar: %+v", control.key, found, control.show, node.Bounds)
				}
			}
			if !test.search {
				if err := tt.Click(view.text("native.readerActions")); err != nil {
					t.Fatal(err)
				}
				if err := tt.Click(view.text("native.search")); err != nil || !view.interactions.searchOpen {
					t.Fatalf("search is not reachable from overflow: %v", err)
				}
			}
		})
	}
}
