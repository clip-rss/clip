package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const maxProbeImageBytes = 8 << 20

type imageProbeResult struct {
	image  ui.ImageSource
	player *ui.VideoPlayer
	err    error
}

type imageProbeCompletion struct {
	block  *readerBlock
	result imageProbeResult
}

func fetchProbeImage(ctx context.Context, client *fetcher.Client, raw, articleURL string) imageProbeResult {
	request, err := buildMediaRequest(raw, articleURL)
	if err != nil {
		return imageProbeResult{err: err}
	}
	resp, err := client.FetchMedia(ctx, request.URL, request.Header.Get("Referer"), nil)
	if err != nil {
		return imageProbeResult{err: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return imageProbeResult{err: fmt.Errorf("image server returned HTTP %d", resp.StatusCode)}
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.HasPrefix(contentType, "image/") {
		return imageProbeResult{err: fmt.Errorf("response is not an image: %s", contentType)}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeImageBytes+1))
	if err != nil {
		return imageProbeResult{err: err}
	}
	if len(data) > maxProbeImageBytes {
		return imageProbeResult{err: fmt.Errorf("image exceeds 8 MiB prototype limit")}
	}
	if strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]) == "image/gif" {
		decoder, err := ui.NewGIFDecoder(data)
		if err != nil {
			return imageProbeResult{err: fmt.Errorf("decode GIF: %w", err)}
		}
		player, err := ui.NewVideoPlayer(decoder)
		if err != nil {
			return imageProbeResult{err: err}
		}
		return imageProbeResult{player: player.SetLoop(true)}
	}
	decoded, err := ui.DecodeImage(data)
	if err != nil {
		return imageProbeResult{err: fmt.Errorf("decode image: %w", err)}
	}
	return imageProbeResult{image: decoded}
}

func (s *readerState) loadImage(index int) {
	if index < 0 || index >= len(s.blocks) {
		return
	}
	s.loadImageBlock(&s.blocks[index])
}

func (s *readerState) loadImageBlock(b *readerBlock) {
	if b.Kind != "img" || b.URL == "" || s.imageClient == nil {
		return
	}
	if b.Image != nil || b.GIFPlayer != nil {
		return
	}
	s.imageMu.Lock()
	key := fmt.Sprintf("doc:%d:%p", s.imageGeneration, b)
	if _, busy := s.imagePending[key]; busy {
		s.imageMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.imagePending[key] = cancel
	generation := s.imageGeneration
	b.ImageState = "Loading image…"
	s.imageMu.Unlock()
	client, raw, base := s.imageClient, b.URL, s.articleURL
	services := s.imageServices
	go func() {
		defer cancel()
		result := fetchProbeImage(ctx, client, raw, base)
		s.imageMu.Lock()
		delete(s.imagePending, key)
		current := ctx.Err() == nil && generation == s.imageGeneration
		if current {
			s.imageResults = append(s.imageResults, imageProbeCompletion{block: b, result: result})
		}
		s.imageMu.Unlock()
		if !current && result.player != nil {
			result.player.Close()
		}
		services.Invalidate()
	}()
}

// Only the UI frame applies completed network work to the document model.
func (s *readerState) applyImageResults(contexts ...*ui.Context) {
	s.imageMu.Lock()
	results := s.imageResults
	s.imageResults = nil
	s.imageMu.Unlock()
	if len(results) > 0 && len(contexts) > 0 && s.pendingAnchor < 0 {
		s.preserveTypographyPosition(contexts[0])
	}
	for _, completed := range results {
		b := completed.block
		result := completed.result
		if result.err != nil {
			b.ImageState = "Image failed: " + result.err.Error()
		} else if result.player != nil {
			b.GIFPlayer, b.ImageState = result.player, "GIF playing"
		} else {
			b.Image, b.ImageState = result.image, "Image loaded"
		}
	}
}

// mygo runs LoadImage on a worker. Capture immutable article state here,
// and give each opt-in/retry a fresh cache and cancellable lifetime.
func (s *readerState) enableMarkdownImages() {
	ctx, cancel := context.WithCancel(context.Background())
	s.imageMu.Lock()
	if previous := s.imagePending["markdown"]; previous != nil {
		previous()
	}
	s.imagePending["markdown"] = cancel
	s.imageMu.Unlock()
	client, base := s.imageClient, s.articleURL
	s.markdownOpts = &markdown.Options{LoadImage: func(raw string) (ui.ImageSource, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if client == nil || base == "" {
			return nil, fmt.Errorf("article has no usable HTTP(S) base URL")
		}
		result := fetchProbeImage(ctx, client, raw, base)
		if result.player != nil {
			result.player.Close()
			return nil, fmt.Errorf("animated GIF is not supported in Markdown candidate; use document mode")
		}
		return result.image, result.err
	}}
}

func (s *readerState) cancelImages() {
	s.imageMu.Lock()
	s.imageGeneration++
	for key, cancel := range s.imagePending {
		cancel()
		delete(s.imagePending, key)
	}
	for _, completed := range s.imageResults {
		if completed.result.player != nil {
			completed.result.player.Close()
		}
	}
	s.imageResults = nil
	s.markdownOpts = &markdown.Options{}
	walkReaderBlocks(s.blocks, func(b *readerBlock) {
		if b.Kind == "img" {
			if b.GIFPlayer != nil {
				b.GIFPlayer.Close()
				b.GIFPlayer = nil
			}
			b.Image = nil
			b.ImageState = ""
		}
	})
	s.imageMu.Unlock()
}

func (s *readerState) imageControls(c *ui.Context, index int) {
	s.imageBlockControls(c, &s.blocks[index])
}

func (s *readerState) imageBlockControls(c *ui.Context, b *readerBlock) {
	if b.GIFPlayer != nil {
		width, height := b.GIFPlayer.Size()
		ui.Video(c, b.GIFPlayer).Width(float32(width)).MaxWidthPercent(100).AspectRatio(float32(width) / float32(height)).Label("GIF 动画")
		ui.Button(c, "停止 GIF").OnClick(func() { stopGIFBlock(b) })
		return
	}
	if b.Image != nil {
		ui.Image(c, b.Image).MaxWidth(720).MaxHeight(600)
	} else if b.ImageState != "" {
		ui.Text(c, b.ImageState).Wrap()
	}
	if b.URL != "" && ui.Button(c, "Load image / GIF").Clicked() {
		s.loadImageBlock(b)
	}
}

func (s *readerState) stopGIF(index int) {
	if index >= 0 && index < len(s.blocks) {
		stopGIFBlock(&s.blocks[index])
	}
}

func stopGIFBlock(b *readerBlock) {
	if b.GIFPlayer != nil {
		b.GIFPlayer.Close()
		b.GIFPlayer = nil
		b.ImageState = "GIF stopped"
	}
}
