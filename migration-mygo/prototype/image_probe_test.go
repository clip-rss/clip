package main

import (
	"context"
	"fmt"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/egoist/mygo/ui"
)

func imageTestClient() *fetcher.Client {
	return fetcher.NewClient(fetcher.WithTimeout(3*time.Second), fetcher.WithMaxRetry(0))
}

func TestProbeImageHTTP(t *testing.T) {
	fixtures, err := probeImageFixtures()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, mime, body, failure string }{
		{path: "/image.png"},
		{path: "/image.svg"},
		{path: "/animated.gif"},
		{path: "/broken.png", failure: "HTTP 404"},
		{path: "/text", mime: "text/html", body: "not an image", failure: "not an image"},
		{path: "/invalid", mime: "image/png", body: "invalid PNG", failure: "decode image"},
		{path: "/invalid-gif", mime: "image/gif; charset=binary", body: "invalid GIF", failure: "decode GIF"},
		{path: "/large", mime: "image/png", body: strings.Repeat("x", maxProbeImageBytes+1), failure: "exceeds 8 MiB"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			var referer string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				referer = r.Header.Get("Referer")
				if serveProbeImage(w, r, fixtures) {
					return
				}
				w.Header().Set("Content-Type", tc.mime)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			result := fetchProbeImage(context.Background(), imageTestClient(), server.URL+tc.path, sampleBaseURL)
			if referer != sampleBaseURL {
				t.Fatalf("Referer = %q", referer)
			}
			if tc.failure != "" {
				if result.err == nil || !strings.Contains(result.err.Error(), tc.failure) {
					t.Fatalf("expected %q, got %v", tc.failure, result.err)
				}
				return
			}
			if result.err != nil {
				t.Fatal(result.err)
			}
			if tc.path == "/animated.gif" {
				if result.player == nil {
					t.Fatal("GIF did not create a player")
				}
				defer result.player.Close()
				w, h := result.player.Size()
				if w != 240 || h != 140 || !result.player.Loop() {
					t.Fatalf("GIF size=%dx%d loop=%v", w, h, result.player.Loop())
				}
			} else if result.image == nil || result.player != nil {
				t.Fatalf("expected static image: %+v", result)
			}
		})
	}
}

func TestProbeImagesRequireExplicitLoad(t *testing.T) {
	var requests atomic.Int32
	fixtures, err := probeImageFixtures()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		serveProbeImage(w, r, fixtures)
	}))
	defer server.Close()
	s := newReaderState()
	defer s.cancelImages()
	s.addLocalImageSample(server.URL)
	s.selectArticle(len(s.articles) - 1)
	ui.NewTester(s.view, 1200, 800)
	if s.markdownOpts.LoadImage != nil {
		t.Fatal("Markdown loader enabled without user action")
	}
	s.mode = 1
	ui.NewTester(s.view, 1200, 800)
	if requests.Load() != 0 {
		t.Fatal("rendering fetched images without opt-in")
	}
	s.enableMarkdownImages()
	oldLoader := s.markdownOpts.LoadImage
	source, err := oldLoader("/image.png")
	if err != nil || source == nil || requests.Load() != 1 {
		t.Fatalf("explicit load: image=%v err=%v requests=%d", source, err, requests.Load())
	}
	oldOptions := s.markdownOpts
	s.enableMarkdownImages()
	if oldOptions == s.markdownOpts {
		t.Fatal("retry reused the previous image cache")
	}
	if _, err := oldLoader("/image.png"); err != context.Canceled {
		t.Fatalf("old loader after retry: %v", err)
	}
	loader := s.markdownOpts.LoadImage
	s.selectArticle(0)
	if _, err := loader("/image.png"); err != context.Canceled || requests.Load() != 1 {
		t.Fatalf("stale article loader: err=%v requests=%d", err, requests.Load())
	}
}

func waitImageResult(t *testing.T, s *readerState) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s.imageMu.Lock()
		// A UI event may already have applied a fast completion. Pending is
		// registered synchronously before the worker starts; an empty map
		// therefore also means the requested work has finished.
		ready := len(s.imageResults) > 0 || len(s.imagePending) == 0
		s.imageMu.Unlock()
		if ready {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("image completion timed out")
}

func TestDocumentImageCompletionAndCleanup(t *testing.T) {
	bridge, err := newMediaBridgeWithClient(imageTestClient())
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.close()
	s := newReaderState()
	defer s.cancelImages()
	s.addLocalImageSample(bridge.fixture.URL)
	s.selectArticle(len(s.articles) - 1)
	for i := range s.blocks {
		if s.blocks[i].Kind != "img" {
			continue
		}
		s.loadImage(i)
		waitImageResult(t, s)
		if s.blocks[i].Image != nil || s.blocks[i].GIFPlayer != nil {
			t.Fatal("worker mutated document before the UI frame")
		}
		s.applyImageResults()
		b := s.blocks[i]
		switch {
		case strings.HasSuffix(b.URL, "broken.png"):
			if !strings.Contains(b.ImageState, "HTTP 404") {
				t.Fatal(b.ImageState)
			}
		case strings.HasSuffix(b.URL, "animated.gif"):
			if b.GIFPlayer == nil {
				t.Fatal("GIF was not applied")
			}
			s.stopGIF(i)
			if s.blocks[i].GIFPlayer != nil || s.blocks[i].ImageState != "GIF stopped" {
				t.Fatal("GIF stop failed")
			}
			s.loadImage(i)
			waitImageResult(t, s)
			// Cancellation must also release an unapplied GIF player.
			s.cancelImages()
		case b.Image == nil:
			t.Fatal("static image was not applied")
		}
	}
	s.selectArticle(0)
	if len(s.imageResults) != 0 || len(s.imagePending) != 0 {
		t.Fatal("image work survived article switch")
	}
}

func TestArticleSwitchCancelsImageRequest(t *testing.T) {
	started, canceled := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(canceled)
	}))
	defer server.Close()
	s := newReaderState()
	defer s.cancelImages()
	s.addLocalImageSample(server.URL)
	s.selectArticle(len(s.articles) - 1)
	for i := range s.blocks {
		if s.blocks[i].Kind == "img" {
			s.loadImage(i)
			break
		}
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not start")
	}
	s.selectArticle(0)
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("article switch did not cancel upstream")
	}
}

func TestReaderRendersAndStopsGIF(t *testing.T) {
	bridge, err := newMediaBridgeWithClient(imageTestClient())
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.close()
	s := newReaderState()
	defer s.cancelImages()
	s.names = append(s.names, "GIF rendering regression")
	s.articles = append(s.articles, readerInput{
		ArticleURL: bridge.fixture.URL + "/article",
		Content:    `<h1>GIF rendering regression</h1><img src="/animated.gif" alt="animated stripes">`,
	})
	s.selectArticle(len(s.articles) - 1)
	tt := ui.NewTester(s.view, 1200, 800)
	if err := tt.Click("Load image / GIF"); err != nil {
		t.Fatal(err)
	}
	waitImageResult(t, s)
	tt.Frame()
	box, ok := tt.Find("GIF 动画")
	if !ok || box.W <= 0 || box.H <= 0 || box.Y+box.H > 800 {
		t.Fatalf("loaded GIF has no visible player: box=%+v found=%v texts=%v", box, ok, tt.Texts())
	}
	if !tt.HasText("停止 GIF") {
		t.Fatal("loaded GIF has no stop control")
	}
	x, y := int(box.X+box.W/12), int(box.Y+box.H/2)
	first := tt.Image().RGBAAt(x, y)
	if first != (color.RGBA{35, 115, 190, 255}) {
		t.Fatalf("GIF first frame pixel=%v", first)
	}
	if os.Getenv("CLIP_PROBE_SCREENSHOTS") == "1" {
		dir := filepath.Join("output", "phase01-article-media-screenshots")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, "gif-visible.png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			t.Fatalf("save GIF frame: %v / %v", err, closeErr)
		}
	}
	// Give the decoder worker time to prepare the second frame, then advance
	// the headless window clock through the fixture's 500 ms frame duration.
	time.Sleep(10 * time.Millisecond)
	tt.Advance(500 * time.Millisecond)
	if got := tt.Image().RGBAAt(x, y); got != (color.RGBA{245, 185, 45, 255}) {
		t.Fatalf("GIF did not advance to its yellow frame: %v", got)
	}
	if err := tt.Click("停止 GIF"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("GIF 动画"); ok || !tt.HasText("GIF stopped") {
		t.Fatal("GIF remains visible after stop")
	}
	if err := tt.Click("Load image / GIF"); err != nil {
		t.Fatal(err)
	}
	waitImageResult(t, s)
	tt.Frame()
	if _, ok := tt.Find("GIF 动画"); !ok {
		t.Fatal("GIF did not reappear after reload")
	}
	s.selectArticle(0)
	tt.Frame()
	if tt.HasText("停止 GIF") {
		t.Fatal("GIF controls survived article switch")
	}
}

func TestNestedTableGIFLoadsRendersAndClears(t *testing.T) {
	bridge, err := newMediaBridgeWithClient(imageTestClient())
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.close()
	s := newReaderState()
	defer s.cancelImages()
	s.articles = append(s.articles, readerInput{ArticleURL: bridge.fixture.URL + "/article", Content: `<table><tr><td><table><tr><td><img src="/animated.gif"></td></tr></table></td></tr></table>`})
	s.names = append(s.names, "nested GIF")
	s.selectArticle(len(s.articles) - 1)
	var imageBlock *readerBlock
	walkReaderBlocks(s.blocks, func(b *readerBlock) {
		if b.Kind == "img" {
			imageBlock = b
		}
	})
	if imageBlock == nil {
		t.Fatal("nested image missing")
	}
	tt := ui.NewTester(s.view, 1200, 800)
	waitLoaded := func() {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if imageBlock.GIFPlayer != nil {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("nested GIF failed to load: %s", imageBlock.ImageState)
	}
	if err := tt.Click("Load image / GIF"); err != nil {
		t.Fatal(err)
	}
	waitLoaded()
	tt.Frame()
	box, ok := tt.Find("GIF 动画")
	if !ok || box.W <= 0 || box.H <= 0 {
		t.Fatalf("nested GIF invisible: %+v", box)
	}
	if imageBlock == nil || imageBlock.GIFPlayer == nil {
		t.Fatal("nested result not applied")
	}
	if err := tt.Click("停止 GIF"); err != nil {
		t.Fatal(err)
	}
	if imageBlock.GIFPlayer != nil {
		t.Fatal("nested GIF not stopped")
	}
	if err := tt.Click("Load image / GIF"); err != nil {
		t.Fatal(err)
	}
	waitLoaded()
	tt.Frame()
	if imageBlock.GIFPlayer == nil {
		t.Fatal("nested GIF not reloaded")
	}
	s.selectArticle(0)
	tt.Frame()
	if imageBlock.GIFPlayer != nil || imageBlock.Image != nil {
		t.Fatal("article switch leaked nested media")
	}
}
