package main

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// Opt-in live evidence; normal tests never contact external media servers.
func TestRealMediaRangeThroughClipBridge(t *testing.T) {
	raw, article := os.Getenv("CLIP_REAL_VIDEO"), os.Getenv("CLIP_REAL_VIDEO_ARTICLE")
	if raw == "" {
		t.Skip("set explicit CLIP_REAL_VIDEO and CLIP_REAL_VIDEO_ARTICLE")
	}
	if article == "" {
		t.Fatal("explicit article URL required")
	}
	bridge, err := newMediaBridge()
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.close()
	lease, err := bridge.register(raw, article)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	for _, rangeHeader := range []string{"bytes=0-1023", "bytes=-1024"} {
		req, err := http.NewRequest(http.MethodGet, lease, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Range", rangeHeader)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1025))
		resp.Body.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if resp.StatusCode != http.StatusPartialContent || len(body) != 1024 || !strings.HasPrefix(resp.Header.Get("Content-Range"), "bytes ") {
			t.Fatalf("range=%s status=%d length=%d content-range=%q", rangeHeader, resp.StatusCode, len(body), resp.Header.Get("Content-Range"))
		}
		t.Logf("range=%s status=%d content-range=%s mime=%s", rangeHeader, resp.StatusCode, resp.Header.Get("Content-Range"), resp.Header.Get("Content-Type"))
	}
	bridge.revoke(lease)
	resp, err := client.Get(lease)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("revoked lease status=%d", resp.StatusCode)
	}
}
