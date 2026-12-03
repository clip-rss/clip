package readermedia

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
)

func TestRelayCacheRefererRangeHeadAndRevocation(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Referer") != "https://article.test/" {
			t.Errorf("Referer=%q", r.Header.Get("Referer"))
		}
		w.Header().Set("Content-Type", "image/png")
		http.ServeContent(w, r, "fixture.png", time.Time{}, strings.NewReader("0123456789"))
	}))
	defer server.Close()
	relay, err := New(fetcher.NewClient(fetcher.WithHTTPClient(server.Client())))
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	for _, raw := range []string{"file:///secret", "https://user:password@example.test/image", "javascript:evil()"} {
		if _, err := relay.Register(raw, "https://article.test/post"); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	address, err := relay.Register(server.URL+"/image", "https://article.test/post?private=query")
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		method, rangeHeader, body string
		status                    int
	}{
		{"HEAD", "", "", 200}, // Must not poison the cache with an empty body.
		{"GET", "", "0123456789", 200},
		{"GET", "bytes=2-5", "2345", 206},
		{"HEAD", "", "", 200},
	} {
		req, _ := http.NewRequest(step.method, address, nil)
		req.Header.Set("Range", step.rangeHeader)
		resp, err := relay.local.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != step.status || string(body) != step.body {
			t.Fatalf("%s %s: %d %q %v", step.method, step.rangeHeader, resp.StatusCode, body, err)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("cache calls=%d", calls.Load())
	}
	relay.Revoke(address)
	resp, err := relay.local.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("revoked token status=%d", resp.StatusCode)
	}
}

func TestRelayRevocationCancelsStreamingRange(t *testing.T) {
	started, canceled := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=1-" {
			t.Errorf("lost Range")
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Range", "bytes 1-9/10")
		w.WriteHeader(206)
		_, _ = w.Write([]byte("1"))
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
		close(canceled)
	}))
	defer server.Close()
	relay, err := New(fetcher.NewClient(fetcher.WithHTTPClient(server.Client())))
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	address, _ := relay.Register(server.URL+"/movie", server.URL+"/article")
	req, _ := http.NewRequestWithContext(context.Background(), "GET", address, nil)
	req.Header.Set("Range", "bytes=1-")
	done := make(chan struct{})
	go func() {
		defer close(done)
		resp, err := relay.local.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("stream did not start")
	}
	relay.Revoke(address)
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream was not canceled")
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("native read did not finish")
	}
}
