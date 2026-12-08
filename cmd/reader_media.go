package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/clip-rss/clip/internal/readermedia"
	"github.com/clip-rss/clip/internal/reading"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// All entries and players belong to the UI thread. Workers own only encoded
// image bytes, and can never publish into a replaced article or closed window.
type readerMedia struct {
	relay   *readermedia.Relay
	ctx     context.Context
	cancel  context.CancelFunc
	entries map[string]*readerMediaEntry
	mu      sync.Mutex
	results []readerImageResult
	work    sync.WaitGroup
	slots   chan struct{}
}

type readerMediaEntry struct {
	image         ui.ImageSource
	player        *ui.VideoPlayer
	lease         string
	err           string
	loading       bool
	width, height float32
	decodedBytes  int64
	stopped       bool
}

type readerImageResult struct {
	key  string
	data []byte
	err  error
}

func newReaderMedia(relay *readermedia.Relay) *readerMedia {
	ctx, cancel := context.WithCancel(context.Background())
	return &readerMedia{relay: relay, ctx: ctx, cancel: cancel, entries: map[string]*readerMediaEntry{}, slots: make(chan struct{}, 3)}
}

func (m *readerMedia) close() {
	m.cancel()
	for _, e := range m.entries {
		m.stop(e)
	}
	m.work.Wait()
	m.mu.Lock()
	m.results = nil
	m.mu.Unlock()
	m.entries = nil
}

func (m *readerMedia) stop(e *readerMediaEntry) {
	// Abort Range reads before waiting on the system decoder's shutdown.
	if e.lease != "" {
		m.relay.Revoke(e.lease)
		e.lease = ""
	}
	if e.player != nil {
		e.player.Close()
		e.player = nil
	}
	e.image = nil
	e.decodedBytes = 0
}

func (v *runtimeView) releaseReaderMedia() {
	if v.requests != nil {
		v.requests.CancelImage()
	}
	v.lightboxOpen, v.lightboxKey = false, ""
	if v.media != nil {
		v.media.close()
		v.media = nil
	}
	if v.mediaRelay != nil {
		v.media = newReaderMedia(v.mediaRelay)
	}
}

func (m *readerMedia) load(c *ui.Context, key, raw, base string) {
	e := m.entries[key]
	if e == nil {
		e = &readerMediaEntry{}
		m.entries[key] = e
	}
	if e.loading || e.image != nil || e.player != nil || m.ctx.Err() != nil {
		return
	}
	e.loading, e.err = true, ""
	services := c.Services()
	m.work.Add(1)
	go func() {
		defer m.work.Done()
		select {
		case m.slots <- struct{}{}:
		case <-m.ctx.Done():
			return
		}
		defer func() { <-m.slots }()
		data, err := m.relay.ReadImage(m.ctx, raw, base)
		m.mu.Lock()
		if m.ctx.Err() == nil {
			m.results = append(m.results, readerImageResult{key: key, data: data, err: err})
		}
		m.mu.Unlock()
		services.Invalidate()
	}()
}

func decodeReaderImage(data []byte, e *readerMediaEntry) error {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil {
		if config.Width <= 0 || config.Height <= 0 || config.Width > (16<<20)/config.Height {
			return fmt.Errorf("image exceeds 16 megapixels")
		}
		if format == "avif" {
			if err := validateReaderAVIF(data); err != nil {
				return err
			}
		}
		e.decodedBytes = int64(config.Width) * int64(config.Height) * 4
		if format == "gif" {
			budget, err := readerGIFBudget(data)
			if err != nil {
				return err
			}
			e.decodedBytes = budget
			decoder, err := ui.NewGIFDecoder(data)
			if err != nil {
				return err
			}
			p, err := ui.NewVideoPlayer(decoder)
			if err != nil {
				return err
			}
			e.player = p.SetLoop(true)
		} else {
			e.image, err = ui.DecodeImage(data)
			if err != nil {
				return err
			}
		}
		e.width, e.height = float32(config.Width), float32(config.Height)
		return nil
	}
	// Only XML-like input can be SVG. Preserve raster decoding errors instead
	// of reporting an XML parser error for unsupported or damaged binary images.
	if !bytes.HasPrefix(bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})), []byte("<")) {
		return fmt.Errorf("unsupported image: %w", err)
	}
	// SVG has no eager bitmap allocation at its remote intrinsic dimensions.
	vector, err := ui.ParseSVG(data)
	if err != nil {
		return fmt.Errorf("unsupported image: %w", err)
	}
	e.image = vector
	e.decodedBytes = int64(len(data))
	e.width, e.height = ui.ImageSize(vector)
	if e.width <= 0 || e.height <= 0 {
		e.width, e.height = 640, 360
	}
	return nil
}

func (v *runtimeView) applyReaderMedia(c *ui.Context) {
	m := v.media
	if m == nil {
		return
	}
	m.mu.Lock()
	results := m.results
	m.results = nil
	m.mu.Unlock()
	viewport := v.readerScroll.Bounds(c)
	for _, result := range results {
		e := m.entries[result.key]
		if e == nil {
			continue
		}
		v.preserveReaderMediaPosition(c, viewport, result.key)
		e.loading = false
		err := result.err
		if err == nil {
			err = decodeReaderImage(result.data, e)
		}
		if err == nil {
			var size int64
			for _, cached := range m.entries {
				size += cached.decodedBytes
			}
			for key, cached := range m.entries {
				if size <= 64<<20 {
					break
				}
				if cached.decodedBytes == 0 || key == result.key || v.lightboxOpen && key == v.lightboxKey {
					continue
				}
				handle := v.reader.handles[key]
				if handle == nil {
					continue
				}
				r := handle.Bounds(c)
				if r.Y+r.H < viewport.Y || r.Y > viewport.Y+viewport.H {
					v.preserveReaderMediaPosition(c, viewport, key)
					size -= cached.decodedBytes
					m.stop(cached)
				}
			}
			if size > 64<<20 {
				m.stop(e)
				err = fmt.Errorf("decoded images exceed 64 MiB")
			}
		}
		if err != nil {
			e.decodedBytes = 0
			e.err = err.Error()
		}
	}
}

func (v *runtimeView) preserveReaderMediaPosition(c *ui.Context, viewport ui.Rect, key string) {
	if handle := v.reader.handles[key]; handle != nil {
		if bounds := handle.Bounds(c); bounds.H > 0 && bounds.Y < viewport.Y+readerToolbarHeight {
			v.preserveReaderPosition(c)
		}
	}
}

func (v *runtimeView) readerMediaBlock(c *ui.Context, b reading.Block, key string) ui.Element {
	return ui.Column(c.Key(key)).FillWidth().MinWidth(0).Gap(8).Children(func() {
		if b.Kind == "iframe" || b.Kind == "embed" || b.Kind == "object" {
			ui.Text(c, v.text("native.readerUnsupportedEmbed")).Wrap().FontSize(13).TextColor(c.Theme().TextMuted)
			if b.Text != "" {
				ui.Text(c, b.Text).Wrap()
			}
			v.readerMediaOriginal(c, b)
			return
		}
		m := v.media
		if m == nil {
			ui.Text(c, v.text("native.mediaUnavailable")).Wrap()
			v.readerMediaOriginal(c, b)
			return
		}
		e := m.entries[key]
		if e == nil {
			e = &readerMediaEntry{}
			m.entries[key] = e
		}
		if e.player != nil && e.player.Err() != nil {
			e.err = e.player.Err().Error()
			m.stop(e)
		}
		if e.image != nil || e.player != nil && b.Kind == "img" {
			if !v.lightboxOpen || v.lightboxKey != key {
				// Never enlarge article icons or emoji. A tall image's width must
				// shrink with its height limit to keep both the image and hit box proportional.
				maxWidth := min(e.width, 640*e.width/e.height)
				v.readerMediaImage(c, e).FillWidth().MaxWidth(maxWidth).MaxHeight(640).AspectRatio(e.width / e.height).
					Label(b.Text).Role(ui.RoleButton).TabStop(true).Cursor(ui.CursorZoomIn).OnClick(func() { v.openReaderLightbox(key) })
			}
		} else if e.player != nil {
			if !v.lightboxOpen || v.lightboxKey != key {
				if b.Kind == "audio" {
					ui.Video(c, e.player).Size(1, 1)
				} else {
					ui.Video(c, e.player).FillWidth().AspectRatio(16.0 / 9).MaxHeight(540)
				}
				v.readerPlayerControls(c, e)
			}
		} else {
			if e.err != "" {
				ui.Text(c, v.text("native.mediaFailed")+" · "+e.err).Wrap().FontSize(13).TextColor(c.Theme().Danger).Role(ui.RoleAlert)
			} else if e.loading {
				ui.Text(c, v.text("native.mediaLoading")).FontSize(13).Role(ui.RoleStatus)
			} else if b.Text != "" {
				ui.Text(c, b.Text).Wrap().Italic()
			}
			label := "native.mediaLoad"
			if e.err != "" {
				label = "native.retry"
			}
			shellButton(c, v.text(label)).Disabled(e.loading || b.URL == "").OnClick(func() {
				e.stopped = false
				if b.Kind == "img" {
					m.load(c, key, b.URL, v.reader.base)
				} else {
					v.playReaderMedia(key, b)
				}
			})
			// Start images near the viewport, keeping offscreen documents cheap.
			if b.Kind == "img" && e.err == "" && !e.loading && !e.stopped && b.URL != "" {
				bounds := v.reader.handles[key].Bounds(c)
				viewport := v.readerScroll.Bounds(c)
				if bounds.H == 0 {
					c.Invalidate()
				}
				if bounds.H > 0 && bounds.Y < viewport.Y+viewport.H+300 && bounds.Y+bounds.H > viewport.Y-300 {
					m.load(c, key, b.URL, v.reader.base)
				}
			}
		}
		if e.player != nil && e.player.Err() != nil {
			ui.Text(c, v.text("native.mediaFailed")+" · "+e.player.Err().Error()).Wrap().FontSize(13).TextColor(c.Theme().Danger).Role(ui.RoleAlert)
		}
		if e.player != nil && b.Kind != "img" {
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				if b.Kind != "audio" {
					shellButton(c, v.text("native.mediaExpand")).OnClick(func() { v.openReaderLightbox(key) })
				}
				shellButton(c, v.text("native.mediaStop")).OnClick(func() { v.preserveReaderPosition(c); m.stop(e); e.stopped = true })
			})
		}
		if e.err != "" {
			v.readerMediaOriginal(c, b)
		}
	})
}

func (v *runtimeView) readerMediaOriginal(c *ui.Context, b reading.Block) {
	target := b.URL
	if target == "" {
		target = v.reader.base
	}
	if target != "" {
		ui.Link(c, v.text("reader.toolbar.openInBrowser"), target).FontSize(12).Tooltip(target)
	}
}

func (v *runtimeView) readerMediaImage(c *ui.Context, e *readerMediaEntry) ui.Element {
	if e.player != nil {
		return ui.Video(c, e.player)
	}
	return ui.Image(c, e.image)
}

func (v *runtimeView) playReaderMedia(key string, b reading.Block) {
	m := v.media
	for _, e := range m.entries {
		if e.lease != "" {
			m.stop(e)
		}
	}
	e := m.entries[key]
	lease, err := m.relay.Register(b.URL, v.reader.base)
	if err == nil {
		e.player, err = video.OpenURL(lease)
		if err == nil {
			e.lease, e.err = lease, ""
		} else {
			m.relay.Revoke(lease)
		}
	}
	if err != nil {
		e.err = err.Error()
	}
}

func (v *runtimeView) readerPlayerControls(c *ui.Context, e *readerMediaEntry) {
	p := e.player
	position, duration := p.Position(), p.Duration()
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		label := "native.mediaPlay"
		if p.Playing() {
			label = "native.mediaPause"
		}
		shellButton(c, v.text(label)).OnClick(func() {
			if p.Playing() {
				p.Pause()
			} else {
				p.Play()
			}
		})
		ui.Text(c, fmt.Sprintf("%s / %s", mediaTime(position), mediaTime(duration))).FontSize(12).TextColor(c.Theme().TextMuted)
	})
	if duration > 0 {
		seconds := position.Seconds()
		ui.Slider(c, &seconds, 0, duration.Seconds()).FillWidth().Label(v.text("native.mediaSeek")).OnChange(func() { p.Seek(time.Duration(seconds * float64(time.Second))) })
	}
}

func mediaTime(d time.Duration) string {
	return fmt.Sprintf("%d:%02d", int(d.Seconds())/60, int(d.Seconds())%60)
}

func (v *runtimeView) openReaderLightbox(key string) {
	v.lightboxKey, v.lightboxOpen = key, true
	v.lightboxScale, v.lightboxOffset = 1, ui.Point{}
	v.lightboxRotation = 0
}

func (v *runtimeView) zoomReaderLightbox(factor float32) {
	v.lightboxScale = max(0.25, min(5, v.lightboxScale*factor))
}

const (
	lightboxOutlineColor = "#666666"
	lightboxGlyphColor   = "#f1f1f1"
)

var lightboxZoomOutIcon = lightboxSVG(`<path d="M5 12h14"/>`)
var lightboxZoomInIcon = lightboxSVG(`<path d="M5 12h14M12 5v14"/>`)
var lightboxRotateIcon = lightboxSVG(`<path d="M3 10a9 9 0 1 1 2 8M3 4v6h6"/>`)
var lightboxSaveIcon = lightboxSVG(`<path d="M12 3v12m-5-5 5 5 5-5M5 17v4h14v-4"/>`)
var lightboxCloseIcon = lightboxSVG(`<path d="m6 6 12 12M6 18 18 6"/>`)

func lightboxSVG(body string) *ui.SVG {
	// A wider solid gray stroke outlines the bright inner stroke.
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke-linecap="round" stroke-linejoin="round">
<g stroke="` + lightboxOutlineColor + `" stroke-width="3.5">` + body + `</g>
<g stroke="` + lightboxGlyphColor + `" stroke-width="2">` + body + `</g></svg>`))
}

func lightboxIconButton(c *ui.Context, label string, icon *ui.SVG) ui.Element {
	c = c.Key(label)
	return readerActionBase(c).Label(label).Tooltip(label).Children(func() {
		// Image preserves both stroke colors; Icon tints its entire silhouette.
		ui.Image(c, icon).Size(16, 16).Fit(ui.Contain).AccessHidden(true)
	})
}

func (v *runtimeView) readerLightbox(c *ui.Context) {
	if !v.lightboxOpen || v.media == nil {
		return
	}
	e := v.media.entries[v.lightboxKey]
	if e == nil || e.image == nil && e.player == nil {
		v.lightboxOpen = false
		return
	}
	theme := v.shellTheme("dark", true)
	ui.Themed(c, &theme).Children(func() {
		ui.DialogBase(c.Key("reader-lightbox"), &v.lightboxOpen, func(backdrop, panel ui.Element) {
			backdrop.Background(ui.RGBA(0, 0, 0, 0.85))
			width, height := c.Size()
			panel.Width(width - 32).Height(height - 32).Padding(12).Gap(12).Background(ui.Transparent)
			viewer := ui.Box(c).FillWidth().Grow(1).MinHeight(0).Clip().Center()
			if e.image != nil || e.lease == "" {
				viewer.HandleInput(func(event ui.InputEvent) bool {
					switch event.Kind {
					case ui.InputScroll:
						// One wheel notch (40 DIPs) matches the zoom buttons;
						// smaller touchpad deltas change the scale smoothly.
						v.zoomReaderLightbox(float32(math.Pow(1.25, -float64(event.DY)/40)))
					case ui.InputZoom:
						v.zoomReaderLightbox(event.Scale)
					default:
						return false
					}
					c.Invalidate()
					return true
				})
			}
			viewer.Children(func() {
				v.readerMediaImage(c, e).Fill().Fit(ui.Contain).Scale(v.lightboxScale, v.lightboxScale).Rotate(v.lightboxRotation).
					Draggable(&v.lightboxOffset, ui.DraggableOptions{})
				r := viewer.Bounds()
				bottom := float32(12)
				w, h := e.width, e.height
				if e.player != nil {
					pw, ph := e.player.Size()
					w, h = float32(pw), float32(ph)
				}
				if r.W > 0 && r.H > 0 && w > 0 && h > 0 {
					bottom += max(0, (r.H-r.W*h/w)/2)
				} else if r.W == 0 || r.H == 0 {
					c.Invalidate()
				}
				ui.Row(c.Key("lightbox-controls")).Absolute().Bottom(bottom).LeftPercent(50).TranslatePercent(-50, 0).Gap(4).Padding(6, 10).Radius(99).
					Material(v.readerMaterial()).Children(func() {
					if e.image != nil || e.lease == "" {
						lightboxIconButton(c, v.text("native.mediaZoomOut"), lightboxZoomOutIcon).Disabled(v.lightboxScale <= 0.25).OnClick(func() { v.zoomReaderLightbox(1 / 1.25) })
						lightboxTextButton(c, fmt.Sprintf("%.0f%%", v.lightboxScale*100)).Label(v.text("native.mediaReset")).OnClick(func() { v.lightboxScale, v.lightboxOffset, v.lightboxRotation = 1, ui.Point{}, 0 })
						lightboxIconButton(c, v.text("native.mediaZoomIn"), lightboxZoomInIcon).Disabled(v.lightboxScale >= 5).OnClick(func() { v.zoomReaderLightbox(1.25) })
						lightboxIconButton(c, v.text("reader.lightbox.rotate"), lightboxRotateIcon).OnClick(func() { v.lightboxRotation -= 90 })
						lightboxIconButton(c, v.text("native.mediaSave"), lightboxSaveIcon).Disabled(v.saveReaderImage == nil).OnClick(func() { v.saveLightboxImage() })
					}
					lightboxIconButton(c, v.text("native.close"), lightboxCloseIcon).OnClick(func() { v.lightboxOpen = false })
				})
			})
			if e.lease != "" {
				v.readerPlayerControls(c, e)
			}
			if e.err != "" {
				ui.Text(c, e.err).Wrap().Role(ui.RoleAlert).TextColor(c.Theme().Danger)
			}
		})
	})
	if !v.lightboxOpen && e.lease != "" {
		v.media.stop(e)
	}
}

func lightboxTextButton(c *ui.Context, label string) ui.Element {
	c = c.Key(label)
	button := ui.ButtonBase(c).Height(32).Padding(4, 10).Radius(shellButtonRadius).
		Background(ui.Transparent).TextColor(c.Theme().Text).Label(label).Transition(shellColorMotion())
	if button.Hovered() {
		button.Background(c.Theme().Accent.Alpha(0.1))
	}
	shellButtonMotion(button, shellPressScale)
	return button.Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(ui.Hex(lightboxGlyphColor)).TextStroke(1, ui.Hex(lightboxOutlineColor))
	})
}

func (v *runtimeView) saveLightboxImage() {
	if v.saveReaderImage == nil {
		return
	}
	var raw string
	var find func([]reading.Block, string)
	find = func(blocks []reading.Block, path string) {
		for i, b := range blocks {
			key := fmt.Sprintf("%s/%d", path, i)
			if key == v.lightboxKey {
				raw = b.URL
				return
			}
			for j, cell := range b.Cells {
				find(cell.Blocks, fmt.Sprintf("%s/cell%d", key, j))
			}
		}
	}
	find(v.reader.blocks, "body")
	if strings.TrimSpace(raw) != "" {
		v.saveReaderImage(raw, v.reader.base)
	}
}
