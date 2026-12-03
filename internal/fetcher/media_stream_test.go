package fetcher

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMediaStreamsBeyondHeaderDeadlineAndStillCancels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("first"))
		w.(http.Flusher).Flush()
		time.Sleep(80 * time.Millisecond)
		_, _ = w.Write([]byte("last"))
	}))
	defer server.Close()
	c := NewClient(WithTimeout(40 * time.Millisecond))
	resp, err := c.FetchMedia(context.Background(), server.URL, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || string(body) != "firstlast" {
		t.Fatalf("stream truncated by feed timeout: %q %v", body, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	resp, err = c.FetchMedia(ctx, server.URL, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	_, err = io.ReadAll(resp.Body)
	resp.Body.Close()
	if err == nil {
		t.Fatal("canceled stream kept reading")
	}
}
