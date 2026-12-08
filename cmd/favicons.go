package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/egoist/mygo/ui"
)

type faviconEntry struct {
	image ui.ImageSource
	retry time.Time
}

// Only the UI thread reads or applies entries. Workers post results back to
// that thread; closing also invalidates callbacks already queued there.
type faviconCache struct {
	ctx     context.Context
	cancel  context.CancelFunc
	client  *fetcher.Client
	update  func(func())
	entries map[string]faviconEntry
	slots   chan struct{}
	work    sync.WaitGroup
}

func newFaviconCache(parent context.Context, client *fetcher.Client, update func(func())) *faviconCache {
	ctx, cancel := context.WithCancel(parent)
	return &faviconCache{ctx: ctx, cancel: cancel, client: client, update: update, entries: make(map[string]faviconEntry), slots: make(chan struct{}, 4)}
}

func (f *faviconCache) close() { f.cancel(); f.work.Wait() }

func (f *faviconCache) get(raw string) ui.ImageSource {
	if raw == "" || f.ctx.Err() != nil {
		return nil
	}
	if entry, ok := f.entries[raw]; ok {
		if entry.image != nil || time.Now().Before(entry.retry) {
			return entry.image
		}
	}
	if _, exists := f.entries[raw]; !exists && len(f.entries) >= 256 {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil
	}
	f.entries[raw] = faviconEntry{retry: time.Now().Add(5 * time.Minute)}
	f.work.Add(1)
	go func() {
		defer f.work.Done()
		select {
		case f.slots <- struct{}{}:
		case <-f.ctx.Done():
			return
		}
		defer func() { <-f.slots }()
		ctx, cancel := context.WithTimeout(f.ctx, 8*time.Second)
		defer cancel()
		image, err := fetchFavicon(ctx, f.client, raw)
		if f.ctx.Err() != nil {
			return
		}
		f.update(func() {
			if f.ctx.Err() != nil {
				return
			}
			entry := f.entries[raw]
			if err == nil {
				entry.image = image
			}
			f.entries[raw] = entry
		})
	}()
	return nil
}

func fetchFavicon(ctx context.Context, client *fetcher.Client, raw string) (ui.ImageSource, error) {
	response, err := client.FetchMedia(ctx, raw, "", nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("favicon HTTP %d", response.StatusCode)
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("favicon exceeds 1 MiB")
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0, 0, 1, 0}) {
		return decodeFaviconICO(data)
	}
	if config, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		if config.Width <= 0 || config.Height <= 0 || config.Width > 1024 || config.Height > 1024 {
			return nil, fmt.Errorf("favicon dimensions exceed 1024 pixels")
		}
		return ui.DecodeImage(data)
	}
	// SVG parsing does not allocate a bitmap at the remote intrinsic size.
	if vector, err := ui.ParseSVG(data); err == nil {
		return vector, nil
	}
	return nil, fmt.Errorf("unsupported favicon image")
}
