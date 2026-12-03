// Package readermedia gives native decoders cancellable media URLs backed by
// Clip's existing proxy, cookie jar, Referer rules and 64 MiB image cache.
package readermedia

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/mediaproxy"
	"github.com/clip-rss/clip/internal/reading"
)

type entry struct {
	target, base string
	ctx          context.Context
	cancel       context.CancelFunc
}

type Relay struct {
	mu       sync.RWMutex
	entries  map[string]entry
	closed   bool
	listener net.Listener
	server   *http.Server
	proxy    http.Handler
	local    *http.Client
}

func New(client *fetcher.Client) (*Relay, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	r := &Relay{entries: map[string]entry{}, listener: l,
		proxy: mediaproxy.New(client).Middleware(http.NotFoundHandler()),
		local: &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 35 * time.Second}}
	r.server = &http.Server{Handler: http.HandlerFunc(r.serve), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = r.server.Serve(l) }()
	return r, nil
}

func (r *Relay) Register(raw, base string) (string, error) {
	target := reading.ResolveURL(raw, base, true)
	if reading.BaseURL(target) == "" {
		return "", fmt.Errorf("unsupported media URL")
	}
	var nonce [24]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(nonce[:])
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return "", fmt.Errorf("media relay closed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.entries[token] = entry{target: target, base: base, ctx: ctx, cancel: cancel}
	return "http://" + r.listener.Addr().String() + "/media/" + token, nil
}

func (r *Relay) Revoke(address string) {
	u, err := url.Parse(address)
	if err != nil || u.Host != r.listener.Addr().String() {
		return
	}
	token := strings.TrimPrefix(u.Path, "/media/")
	r.mu.Lock()
	e, ok := r.entries[token]
	delete(r.entries, token)
	r.mu.Unlock()
	if ok {
		e.cancel()
	}
}

func (r *Relay) serve(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(req.URL.Path, "/media/")
	r.mu.RLock()
	e, ok := r.entries[token]
	r.mu.RUnlock()
	if !ok || !strings.HasPrefix(req.URL.Path, "/media/") || e.ctx.Err() != nil {
		http.NotFound(w, req)
		return
	}
	ctx, cancel := context.WithCancel(req.Context())
	defer cancel()
	stop := context.AfterFunc(e.ctx, cancel)
	defer stop()
	forward := req.Clone(ctx)
	forward.URL = &url.URL{Path: mediaproxy.PathPrefix, RawQuery: url.Values{"u": {e.target}, "r": {e.base}}.Encode()}
	r.proxy.ServeHTTP(w, forward)
}

// ReadImage bounds encoded data for decoding. Streaming video never uses it.
func (r *Relay) ReadImage(ctx context.Context, raw, base string) ([]byte, error) {
	address, err := r.Register(raw, base)
	if err != nil {
		return nil, err
	}
	defer r.Revoke(address)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := r.local.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("image HTTP %d", resp.StatusCode)
	}
	if !strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "image/") {
		return nil, fmt.Errorf("response is not an image")
	}
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("image exceeds 32 MiB")
	}
	return data, nil
}

func (r *Relay) Close() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	for token, e := range r.entries {
		e.cancel()
		delete(r.entries, token)
	}
	r.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := r.server.Shutdown(ctx); err != nil {
		_ = r.server.Close()
	}
	r.local.CloseIdleConnections()
}
