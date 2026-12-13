package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/readermedia"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func readerTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 640, 320))
	for y := 0; y < 320; y++ {
		for x := 0; x < 640; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x / 3), uint8(y / 2), 180, 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestReaderImagesKeepIntrinsicSizeAndShrinkProportionally(t *testing.T) {
	for _, viewportWidth := range []int{360, 800} {
		for _, fixture := range []struct {
			name          string
			width, height int
			wantW, wantH  [2]float32
		}{
			{"emoji", 24, 24, [2]float32{24, 24}, [2]float32{24, 24}},
			{"icon", 48, 24, [2]float32{48, 48}, [2]float32{24, 24}},
			{"small-photo", 320, 160, [2]float32{312, 320}, [2]float32{156, 160}},
			{"large-photo", 1280, 640, [2]float32{312, 752}, [2]float32{156, 376}},
			{"tall-photo", 200, 1600, [2]float32{80, 80}, [2]float32{640, 640}},
			{"wide-photo", 1600, 200, [2]float32{312, 752}, [2]float32{39, 94}},
		} {
			t.Run(fmt.Sprintf("%s/%d", fixture.name, viewportWidth), func(t *testing.T) {
				v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{
					ID: 1, Title: "Image dimensions", Content: `<p>Before image</p><img src="/image.png" alt="Sized image"><p>After image</p>`,
				}}
				v.settings.ReaderWidth = "full"
				v.prepareReader()
				v.media = newReaderMedia(nil)
				t.Cleanup(v.media.close)
				v.media.entries["body/1"] = &readerMediaEntry{
					image: ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, fixture.width, fixture.height))),
					width: float32(fixture.width), height: float32(fixture.height),
				}
				// Tall enough that the image is not clipped: v0.11 reports the
				// visible box of an element, cut by the reader's scroll container.
				tt := ui.NewTester(v.readerPane, viewportWidth, 1200)
				picture, ok := tt.AccessByRole(ui.RoleButton, "Sized image")
				index := 0
				if viewportWidth == 800 {
					index = 1
				}
				if !ok || math.Abs(float64(picture.Bounds.W-fixture.wantW[index])) > 0.01 || math.Abs(float64(picture.Bounds.H-fixture.wantH[index])) > 0.01 {
					t.Fatalf("image enlarged or lost aspect ratio: %+v, want %vx%v", picture.Bounds, fixture.wantW[index], fixture.wantH[index])
				}
				if err := tt.Click("Sized image"); err != nil || !v.lightboxOpen {
					t.Fatalf("resized image lost its lightbox action: %v", err)
				}
			})
		}
	}
}

func TestReaderSmallGIFAndSVGKeepIntrinsicSize(t *testing.T) {
	frame := image.NewPaletted(image.Rect(0, 0, 24, 24), color.Palette{color.Black, color.White})
	var animation bytes.Buffer
	if err := gif.EncodeAll(&animation, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []struct {
		name string
		data []byte
	}{
		{"gif", animation.Bytes()},
		{"svg", []byte(`<svg viewBox="0 0 24 24"><rect width="24" height="24" fill="#2563eb"/></svg>`)},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Content: `<img src="/icon" alt="Small icon">`}}
			v.prepareReader()
			v.media = newReaderMedia(nil)
			t.Cleanup(v.media.close)
			e := &readerMediaEntry{}
			if err := decodeReaderImage(fixture.data, e); err != nil {
				t.Fatal(err)
			}
			v.media.entries["body/0"] = e
			tt := ui.NewTester(v.readerPane, 800, 600)
			icon, ok := tt.AccessByRole(ui.RoleButton, "Small icon")
			if !ok || icon.Bounds.W != 24 || icon.Bounds.H != 24 {
				t.Fatalf("small %s image was enlarged: %+v", fixture.name, icon.Bounds)
			}
		})
	}
}

func TestReaderMediaLoadLightboxZoomDragAndRelease(t *testing.T) {
	data := readerTestPNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	}))
	defer server.Close()
	relay, err := readermedia.New(fetcher.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	v := &runtimeView{settings: store.DefaultSettings(), mediaRelay: relay, selected: &store.Item{ID: 1, URL: server.URL + "/article", Title: "Media article", Content: `<img src="/image.png" alt="Reading image">`}}
	v.settings.Language = "en"
	defer func() {
		if v.media != nil {
			v.media.close()
		}
	}()
	tt := ui.NewTester(v.readerPane, 800, 600)
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		tt.Frame()
		if e := v.media.entries["body/0"]; e != nil && e.image != nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	e := v.media.entries["body/0"]
	if e == nil || e.image == nil {
		t.Fatalf("image did not load: %+v", e)
	}
	imageBounds, ok := tt.Find("Reading image")
	if !ok {
		t.Fatal("loaded article image missing")
	}
	tt.Move(imageBounds.X+imageBounds.W/2, imageBounds.Y+imageBounds.H/2)
	if tt.Cursor() != ui.CursorZoomIn {
		t.Fatal("article image hover does not show the zoom-in cursor")
	}
	if err := tt.Click("Reading image"); err != nil {
		t.Fatal(err)
	}
	if !v.lightboxOpen {
		t.Fatal("image lightbox missing")
	}
	tt.Frame()
	tt.Frame()
	scrollBefore := v.readerScroll.Y
	tt.Wheel(300, 200, 0, -40)
	if v.lightboxScale != 1.25 || !tt.HasText("125%") {
		t.Fatalf("wheel up did not zoom the image and update its percentage: %v", v.lightboxScale)
	}
	tt.Wheel(300, 200, 0, 40)
	if v.lightboxScale != 1 {
		t.Fatalf("wheel down did not zoom out: %v", v.lightboxScale)
	}
	for _, zoom := range []struct {
		delta, want float32
	}{{-2000, 5}, {2000, 0.25}} {
		tt.Wheel(300, 200, 0, zoom.delta)
		tt.Wheel(300, 200, 0, zoom.delta)
		if v.lightboxScale != zoom.want || v.readerScroll.Y != scrollBefore {
			t.Fatalf("wheel zoom escaped bounds or scrolled the article: scale=%v scroll=%v", v.lightboxScale, v.readerScroll.Y)
		}
	}
	if err := tt.Click(v.text("native.mediaReset")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.text("native.mediaZoomIn")); err != nil {
		t.Fatal(err)
	}
	if v.lightboxScale <= 1 {
		t.Fatal("zoom did not change")
	}
	tt.Press(300, 200)
	tt.Move(360, 250)
	tt.Release(360, 250)
	if v.lightboxOffset == (ui.Point{}) {
		t.Fatal("image drag did not move")
	}
	offset := v.lightboxOffset
	tt.Wheel(300, 200, 0, -40)
	if v.lightboxOffset != offset {
		t.Fatal("wheel zoom discarded the dragged image position")
	}
	if err := tt.Click(v.text("native.mediaReset")); err != nil {
		t.Fatal(err)
	}
	if v.lightboxScale != 1 || v.lightboxOffset != (ui.Point{}) {
		t.Fatal("reset failed")
	}
	tt.Key(0, ui.KeyEscape)
	if v.lightboxOpen {
		t.Fatal("Escape did not close lightbox")
	}
	if !tt.Focused("Reading image") {
		t.Fatal("closing lightbox did not return focus to image")
	}
	tt.Key(0, ui.KeyEnter)
	if !v.lightboxOpen {
		t.Fatal("focused image did not open with Enter")
	}
	tt.Key(0, ui.KeyEscape)
	old := v.media
	v.clearArticle()
	if old.ctx.Err() == nil || len(old.entries) != 0 || len(old.results) != 0 {
		t.Fatal("clearing article retained media")
	}
}

func TestReaderImageCompletionKeepsVisibleTextInPlace(t *testing.T) {
	for _, test := range []struct {
		name              string
		imageAbove, wheel bool
	}{
		{name: "below viewport"},
		{name: "above viewport", imageAbove: true},
		{name: "below viewport while scrolling", wheel: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			const picture = `<img src="https://example.test/image" alt="article image">`
			const text = "A long paragraph that remains partially visible. "
			source := `<p>` + strings.Repeat(text, 60) + `</p>`
			imageKey, paragraphKey := "body/1", "body/0"
			if test.imageAbove {
				source = picture + source
				imageKey, paragraphKey = paragraphKey, imageKey
			} else {
				source += picture
			}
			view := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Title: "Article", Content: source + strings.Repeat("<p>More content</p>", 30)}}
			view.settings.LiquidGlass = false
			view.prepareReader()
			view.media = newReaderMedia(nil)
			t.Cleanup(view.media.close)
			view.media.entries[imageKey] = &readerMediaEntry{loading: true}
			var ctx *ui.Context
			window := ui.NewTester(func(c *ui.Context) { ctx = c; view.readerPane(c) }, 640, 420)
			paragraph := view.reader.handles[paragraphKey]
			view.readerScroll.Y = paragraph.Bounds(ctx).Y - readerToolbarHeight + 32
			window.Frame()
			start := paragraph.Bounds(ctx).Y
			if test.wheel {
				window.Wheel(320, 220, 0, 96)
				window.Advance(30 * time.Millisecond)
			}
			before := paragraph.Bounds(ctx)
			if before.Y >= readerToolbarHeight || before.Y+before.H <= readerToolbarHeight {
				t.Fatalf("test paragraph is not partially visible: %+v", before)
			}
			view.media.results = []readerImageResult{{key: imageKey, data: readerTestPNG(t)}}
			window.Frame()
			after := paragraph.Bounds(ctx)
			// Layout rounds sub-pixel offsets between frames (24 vs 24.00003 on
			// macOS); the contract is that the paragraph does not move visibly.
			if !test.wheel && math.Abs(float64(after.Y-before.Y)) > 0.01 || test.wheel && after.Y > before.Y {
				t.Fatalf("image completion moved the visible paragraph from %g to %g", before.Y, after.Y)
			}
			if test.wheel {
				window.Advance(150 * time.Millisecond)
				if distance := start - paragraph.Bounds(ctx).Y; distance < 95.99 || distance > 96.01 {
					t.Fatalf("an image below the viewport changed the wheel scroll distance: %g", distance)
				}
			}
		})
	}
}

func TestReaderImageFailureReflowAndPerArticleScrollRestore(t *testing.T) {
	v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Title: "Long", Content: `<img src="https://example.test/image" alt="image">` + strings.Repeat("<p>Visible paragraph for reflow</p>", 100)}}
	v.media = newReaderMedia(nil)
	defer func() {
		if v.media != nil {
			v.media.close()
		}
	}()
	// No relay: deliver a controlled completion without doing network work.
	v.media.entries["body/0"] = &readerMediaEntry{loading: true}
	var c *ui.Context
	tt := ui.NewTester(func(ctx *ui.Context) { c = ctx; v.readerPane(ctx) }, 800, 600)
	// prepareReader replaces the controller on a new document; use a test-owned one.
	v.media = newReaderMedia(nil)
	v.media.entries["body/0"] = &readerMediaEntry{loading: true}
	tt.Scroll(600, 350, 0, 1400)
	visible := func() string {
		top := v.readerScroll.Bounds(c).Y + readerToolbarHeight
		for _, key := range v.reader.order {
			r := v.reader.handles[key].Bounds(c)
			if r.H > 0 && r.Y+r.H > top {
				return key
			}
		}
		return ""
	}
	before := visible()
	v.media.results = []readerImageResult{{key: "body/0", data: readerTestPNG(t)}}
	tt.Frame()
	tt.Frame()
	if after := visible(); before == "" || before != after {
		t.Fatalf("image reflow moved %q to %q", before, after)
	}
	v.readerReflow = true
	v.settings.ReaderFontSize = 24
	tt.Frame()
	tt.Frame()
	if after := visible(); before != after {
		t.Fatalf("typography reflow moved %q to %q", before, after)
	}
	position := v.readerScroll.Y
	v.selected = &store.Item{ID: 2, Title: "Second", Content: strings.Repeat("<p>Second paragraph</p>", 60)}
	tt.Frame()
	if v.readerScroll.Y != 0 {
		t.Fatal("new article inherited scroll")
	}
	v.selected = &store.Item{ID: 1, Title: "Long", Content: `<img src="https://example.test/image" alt="image">` + strings.Repeat("<p>Visible paragraph for reflow</p>", 100)}
	tt.Frame()
	tt.Frame()
	if v.readerScroll.Y != position {
		t.Fatalf("scroll restore=%g want=%g", v.readerScroll.Y, position)
	}
}

func TestReaderGIFBudgetAndDecoderRejectOversizedAnimations(t *testing.T) {
	frame := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.Black, color.White})
	var out bytes.Buffer
	if err := gif.EncodeAll(&out, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	e := &readerMediaEntry{}
	if err := decodeReaderImage(out.Bytes(), e); err != nil {
		t.Fatal(err)
	}
	if e.player == nil {
		t.Fatal("GIF not animated")
	}
	e.player.Close()
	oversized := append([]byte(nil), out.Bytes()...)
	binary.LittleEndian.PutUint16(oversized[6:8], 4096)
	binary.LittleEndian.PutUint16(oversized[8:10], 4096)
	if _, err := readerGIFBudget(oversized); err == nil {
		t.Fatal("unbounded GIF canvas accepted")
	}
	if err := decodeReaderImage([]byte("broken image"), &readerMediaEntry{}); err == nil {
		t.Fatal("broken image accepted")
	}
}
