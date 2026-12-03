package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/egoist/mygo/ui"
)

func TestMediaRequestContract(t *testing.T) {
	r, err := buildMediaRequest("../movie.mp4", "https://example.com/feed/article")
	if err != nil {
		t.Fatal(err)
	}
	if r.URL != "https://example.com/movie.mp4" || r.Header.Get("Referer") != "https://example.com/feed/article" {
		t.Fatalf("%+v", r)
	}
	r, err = buildMediaRequest("../movie.mp4", "  https://example.com/feed/article#section  ")
	if err != nil || r.URL != "https://example.com/movie.mp4" || r.Header.Get("Referer") != sampleBaseURL {
		t.Fatalf("normalized article base: %+v, %v", r, err)
	}
	for _, raw := range []string{"javascript:alert(1)", "data:video/mp4;base64,abc", "file:///tmp/movie.mp4", "mailto:a@example.com", "https://user:pass@example.com/a.mp4"} {
		if _, err := buildMediaRequest(raw, sampleBaseURL); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestMediaBridgeForwardsRefererAndRange(t *testing.T) {
	bridge, err := newMediaBridge()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bridge.close)
	proxyURL, err := bridge.register(bridge.fixtureURL, sampleBaseURL)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodGet, proxyURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=0-127")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusPartialContent || len(body) != 128 {
		t.Fatalf("status=%d body=%d", resp.StatusCode, len(body))
	}
	if got := resp.Header.Get("Content-Range"); got != "bytes 0-127/3052" {
		t.Fatalf("Content-Range=%q", got)
	}
	if bridge.lastReferer != "https://example.com/" || bridge.lastRange != "bytes=0-127" {
		t.Fatalf("upstream headers Referer=%q Range=%q", bridge.lastReferer, bridge.lastRange)
	}
}

func TestMediaBridgeUsesClipClientAndOriginReferer(t *testing.T) {
	var received http.Header
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r.Header.Clone()
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/movie.mp4", http.StatusFound)
			return
		}
		http.ServeContent(w, r, "movie.mp4", time.Time{}, strings.NewReader("0123456789"))
	}))
	t.Cleanup(upstream.Close)
	httpClient := &http.Client{Timeout: 2 * time.Second}
	client := fetcher.NewClient(fetcher.WithHTTPClient(httpClient), fetcher.WithUserAgent("ClipNativeProbe"), fetcher.WithMaxRetry(0))
	u, _ := url.Parse(upstream.URL)
	httpClient.Jar.SetCookies(u, []*http.Cookie{{Name: "fixture", Value: "shared"}})
	bridge, err := newMediaBridgeWithClient(client)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bridge.close)
	proxyURL, err := bridge.register(upstream.URL+"/redirect", "https://news.example/private/article?secret=query#fragment")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, byteRange, body, contentRange string
		status                                int
	}{
		{http.MethodGet, "bytes=6-9", "6789", "bytes 6-9/10", 206},
		{http.MethodHead, "", "", "", 200},
		{http.MethodGet, "bytes=99-", "invalid range: failed to overlap\n", "bytes */10", 416},
	} {
		req, _ := http.NewRequest(tc.method, proxyURL, nil)
		req.Header.Set("Range", tc.byteRange)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != tc.status || string(body) != tc.body || resp.Header.Get("Content-Range") != tc.contentRange {
			t.Fatalf("%s %s: status=%d body=%q headers=%v err=%v", tc.method, tc.byteRange, resp.StatusCode, body, resp.Header, err)
		}
		if received.Get("Referer") != "https://news.example/" || received.Get("Cookie") != "fixture=shared" || received.Get("User-Agent") != "ClipNativeProbe" {
			t.Fatalf("Clip client not reused: %v", received)
		}
	}
}

func TestMediaBridgeRevokeCancelsActiveRequest(t *testing.T) {
	started, canceled := make(chan struct{}), make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(canceled)
	}))
	t.Cleanup(upstream.Close)
	bridge, err := newMediaBridgeWithClient(fetcher.NewClient(fetcher.WithMaxRetry(0)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bridge.close)
	proxyURL, err := bridge.register(upstream.URL, sampleBaseURL)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		resp, err := http.Get(proxyURL)
		if err == nil {
			resp.Body.Close()
		}
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream did not start")
	}
	bridge.revoke(proxyURL)
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("revocation did not cancel upstream")
	}
	<-done
	resp, err := http.Get(proxyURL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("revoked token still usable: %d", resp.StatusCode)
	}
	bridge.close()
	if _, err := bridge.register(upstream.URL, sampleBaseURL); err == nil {
		t.Fatal("registered after close")
	}
}

func TestReaderSwitchAndStopRevokeMediaLease(t *testing.T) {
	bridge, err := newMediaBridge()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bridge.close)
	for _, action := range []string{"article", "mode", "stop"} {
		t.Run(action, func(t *testing.T) {
			s := newReaderState()
			s.media = bridge
			lease, err := bridge.register(bridge.fixtureURL, sampleBaseURL)
			if err != nil {
				t.Fatal(err)
			}
			s.blocks[0].MediaLease = lease
			s.mediaStatus = "old"
			switch action {
			case "article":
				s.selectArticle(1)
			case "mode":
				tt := ui.NewTester(s.view, 1200, 800)
				if err := tt.Click("Markdown 候选"); err != nil {
					t.Fatal(err)
				}
			case "stop":
				s.closeMediaPlayers()
			}
			bridge.mu.RLock()
			remaining := len(bridge.entries)
			bridge.mu.RUnlock()
			if remaining != 0 || s.mediaStatus != "" {
				t.Fatalf("stale lease/status: %d/%s", remaining, s.mediaStatus)
			}
		})
	}
}

func TestNestedTableMediaLeaseRevoked(t *testing.T) {
	bridge, err := newMediaBridgeWithClient(imageTestClient())
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.close()
	s := newReaderState()
	s.media = bridge
	s.blocks = parseReader(`<table><tr><td><table><tr><td><video src="https://example.com/movie.mp4"></video></td></tr></table></td></tr></table>`)
	var target *readerBlock
	walkReaderBlocks(s.blocks, func(b *readerBlock) {
		if b.Kind == "video" {
			target = b
		}
	})
	if target == nil {
		t.Fatal("nested video missing")
	}
	lease, err := bridge.register(bridge.fixtureURL, sampleBaseURL)
	if err != nil {
		t.Fatal(err)
	}
	target.MediaLease = lease
	s.closeMediaPlayers()
	if target.MediaLease != "" {
		t.Fatal("nested lease retained")
	}
	resp, err := http.Get(lease)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("nested lease usable after stop: %d", resp.StatusCode)
	}
}

func TestMediaBridgeRejectsUnknownTokenAndUnsupportedURL(t *testing.T) {
	bridge, err := newMediaBridge()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(bridge.close)
	if _, err := bridge.register("javascript:alert(1)", sampleBaseURL); err == nil {
		t.Fatal("accepted script URL")
	}
	resp, err := http.Get("http://" + bridge.listener.Addr().String() + "/media/not-a-token")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestMediaPlaceholderShowsRejectedResource(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) { mediaPlaceholder(c, "video", "demo", "javascript:alert(1)", sampleBaseURL) }, 500, 200)
	if !tt.HasText("资源地址被拒绝") || !tt.HasText("原生播放器/代理尚未接入") {
		t.Fatal(tt.Texts())
	}
}
