package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/mediaproxy"
	"github.com/egoist/mygo/ui"
)

//go:embed samples/native-player-test.mp4
var mediaFixtures embed.FS

type mediaRequest struct {
	URL    string
	Header http.Header
	ctx    context.Context
	cancel context.CancelFunc
}

// buildMediaRequest validates an RSS media address before it enters the relay.
func buildMediaRequest(raw, articleURL string) (mediaRequest, error) {
	base := (readerInput{ArticleURL: articleURL}).baseURL()
	if base == "" {
		return mediaRequest{}, fmt.Errorf("article URL is not allowed")
	}
	resolved := resolveReaderURL(raw, base, true)
	if resolved == "" {
		return mediaRequest{}, fmt.Errorf("media URL is not allowed")
	}
	u, err := url.Parse(resolved)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return mediaRequest{}, fmt.Errorf("media URL must be HTTP(S) without credentials")
	}
	h := make(http.Header)
	h.Set("Referer", base)
	h.Set("Accept", "video/*,image/*;q=0.9,*/*;q=0.1")
	return mediaRequest{URL: u.String(), Header: h}, nil
}

type mediaBridge struct {
	server       *http.Server
	listener     net.Listener
	fixture      *httptest.Server
	fixtureURL   string
	mu           sync.RWMutex
	entries      map[string]mediaRequest
	lastReferer  string
	lastRange    string
	proxy        http.Handler
	closed       bool
	shutdownOnce sync.Once
}

func newMediaBridge() (*mediaBridge, error) {
	return newMediaBridgeWithClient(fetcher.NewClient())
}

func newMediaBridgeWithClient(client *fetcher.Client) (*mediaBridge, error) {
	data, err := mediaFixtures.ReadFile("samples/native-player-test.mp4")
	if err != nil {
		return nil, err
	}
	images, err := probeImageFixtures()
	if err != nil {
		return nil, err
	}
	b := &mediaBridge{entries: make(map[string]mediaRequest)}
	b.proxy = mediaproxy.New(client).Middleware(http.NotFoundHandler())
	b.fixture = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if serveProbeImage(w, r, images) {
			return
		}
		if r.URL.Path != "/video.mp4" || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeContent(w, r, "video.mp4", time.Unix(0, 0), bytes.NewReader(data))
	}))
	b.fixtureURL = b.fixture.URL + "/video.mp4"
	b.listener, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.fixture.Close()
		return nil, err
	}
	b.server = &http.Server{Handler: http.HandlerFunc(b.serveHTTP), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = b.server.Serve(b.listener) }()
	return b, nil
}

func (b *mediaBridge) register(raw, articleURL string) (string, error) {
	request, err := buildMediaRequest(raw, articleURL)
	if err != nil {
		return "", err
	}
	var tokenBytes [24]byte
	if _, err := rand.Read(tokenBytes[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(tokenBytes[:])
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return "", fmt.Errorf("media bridge is closed")
	}
	request.ctx, request.cancel = context.WithCancel(context.Background())
	b.entries[token] = request
	return "http://" + b.listener.Addr().String() + "/media/" + token, nil
}

func (b *mediaBridge) revoke(proxyURL string) {
	u, err := url.Parse(proxyURL)
	if err != nil || u.Host != b.listener.Addr().String() {
		return
	}
	token := strings.TrimPrefix(u.Path, "/media/")
	b.mu.Lock()
	entry, ok := b.entries[token]
	delete(b.entries, token)
	b.mu.Unlock()
	if ok {
		entry.cancel()
	}
}

func (b *mediaBridge) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path != path.Clean(r.URL.Path) || !strings.HasPrefix(r.URL.Path, "/media/") {
		http.NotFound(w, r)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, "/media/")
	b.mu.RLock()
	entry, ok := b.entries[token]
	b.mu.RUnlock()
	if !ok || token == "" || strings.Contains(token, "/") {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(entry.ctx, cancel)
	defer stop()
	if entry.ctx.Err() != nil {
		http.NotFound(w, r)
		return
	}
	request := r.Clone(ctx)
	request.URL = &url.URL{Path: mediaproxy.PathPrefix, RawQuery: url.Values{
		"u": {entry.URL}, "r": {entry.Header.Get("Referer")},
	}.Encode()}
	b.mu.Lock()
	origin, _ := url.Parse(entry.Header.Get("Referer"))
	b.lastReferer = origin.Scheme + "://" + origin.Host + "/"
	b.lastRange = r.Header.Get("Range")
	b.mu.Unlock()
	// Reuse Clip's existing Referer-origin, Range, retry, cookies and proxy rules.
	// The public loopback endpoint still accepts only pre-registered tokens.
	b.proxy.ServeHTTP(w, request)
}

func (b *mediaBridge) close() {
	b.shutdownOnce.Do(func() {
		b.mu.Lock()
		b.closed = true
		for token, entry := range b.entries {
			entry.cancel()
			delete(b.entries, token)
		}
		b.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := b.server.Shutdown(ctx); err != nil {
			_ = b.server.Close()
		}
		b.fixture.Close()
	})
}

func (b *mediaBridge) requestSummary() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.lastReferer == "" && b.lastRange == "" {
		return "尚未收到播放器媒体请求"
	}
	return fmt.Sprintf("代理请求 Referer: %s · Range: %s", b.lastReferer, valueOr(b.lastRange, "无"))
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func mediaPlaceholder(c *ui.Context, tag, alt, raw, articleURL string) ui.Element {
	label := "待验证媒体/嵌入：" + tag
	if alt != "" {
		label += " · " + alt
	}
	request, err := buildMediaRequest(raw, articleURL)
	if err != nil {
		label += "（资源地址被拒绝）"
	}
	return ui.Column(c).Gap(4).Padding(8).Children(func() {
		ui.Text(c, label).Wrap()
		if err == nil {
			ui.Link(c, "打开媒体资源", request.URL)
		}
		ui.Text(c, "原生播放器/代理尚未接入正式文章媒体").Wrap()
	})
}
