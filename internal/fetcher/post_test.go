package fetcher

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPostSendsJSONAndReturnsBody(t *testing.T) {
	var gotBody, gotMethod, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	c := NewClient()
	body, status, err := c.Post(context.Background(), srv.URL, []byte(`{"x":1}`), map[string]string{"Authorization": "Bearer k"}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if status != 200 || string(body) != `{"ok":true}` {
		t.Fatalf("status=%d body=%s", status, body)
	}
	if gotMethod != http.MethodPost || gotBody != `{"x":1}` || gotAuth != "Bearer k" {
		t.Fatalf("request = %s body=%s auth=%s", gotMethod, gotBody, gotAuth)
	}
}

func TestPostRetriesServerErrorButNotClientError(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	c := NewClient(WithMaxRetry(1))
	_, status, err := c.Post(context.Background(), srv.URL, []byte(`{}`), nil, 5*time.Second)
	if err == nil || status != http.StatusInternalServerError {
		t.Fatalf("expected 500 error, got status=%d err=%v", status, err)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("5xx should retry once (2 hits), got %d", got)
	}
	if !IsHTTPStatus(err, http.StatusInternalServerError) {
		t.Fatal("error not tagged with status")
	}

	hits.Store(0)
	client := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer client.Close()
	_, _, err = c.Post(context.Background(), client.URL, []byte(`{}`), nil, 5*time.Second)
	if !IsHTTPStatus(err, http.StatusUnauthorized) || hits.Load() != 1 {
		t.Fatalf("4xx must not retry: hits=%d err=%v", hits.Load(), err)
	}
}

func TestPostLoopbackBypassesProxy(t *testing.T) {
	var usedProxy atomic.Bool
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		usedProxy.Store(true)
		http.Error(w, "should not be proxied", http.StatusBadGateway)
	}))
	defer proxy.Close()

	// A local server on 127.0.0.1: the loopback bypass must skip the proxy.
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer local.Close()

	c := NewClient()
	proxyURL := strings.TrimPrefix(proxy.URL, "http://")
	host, port, _ := strings.Cut(proxyURL, ":")
	var portNum int
	for _, ch := range port {
		portNum = portNum*10 + int(ch-'0')
	}
	c.SetProxy(host, portNum)

	body, _, err := c.Post(context.Background(), local.URL, []byte(`{}`), nil, 5*time.Second)
	if err != nil {
		t.Fatalf("loopback POST failed: %v", err)
	}
	if usedProxy.Load() {
		t.Fatal("loopback request was sent through the proxy")
	}
	if string(body) != `{"ok":true}` {
		t.Fatalf("body = %s", body)
	}
}

func TestIsLoopbackHost(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "localhost", "::1", "127.0.0.2", "app.localhost"} {
		if !isLoopbackHost(host) {
			t.Errorf("%s should be loopback", host)
		}
	}
	for _, host := range []string{"api.example.com", "10.0.0.1", "192.168.1.1", ""} {
		if isLoopbackHost(host) {
			t.Errorf("%s should not be loopback", host)
		}
	}
}
