package summary

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/clip-rss/clip/internal/fetcher"
)

type rewriteTransport struct {
	target string
	base   http.RoundTripper
}

func (r rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	copy := req.Clone(req.Context())
	target, _ := url.Parse(r.target)
	copy.URL.Scheme, copy.URL.Host = target.Scheme, target.Host
	return r.base.RoundTrip(copy)
}

func newClient(t *testing.T, handler http.HandlerFunc) *fetcher.Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client := &http.Client{Transport: rewriteTransport{target: srv.URL, base: srv.Client().Transport}}
	return fetcher.NewClient(fetcher.WithHTTPClient(client))
}

// Post ignores the base URL because the test client rewrites the host; we only
// assert the path, method, auth header and body shape.
func TestOpenAICompatibleRequestShape(t *testing.T) {
	var gotPath, gotMethod, gotAuth string
	var gotBody chatRequest
	client := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotMethod, gotAuth = r.URL.Path, r.Method, r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"- one\n- two"}}]}`))
	})
	p := &OpenAICompatible{Client: client}
	cfg := Config{BaseURL: "https://api.example.test/v1", Model: "test-model", APIKey: "secret", Language: "en"}
	got, err := p.Summarize(context.Background(), cfg, "Title", "Body text")
	if err != nil {
		t.Fatal(err)
	}
	if got != "- one\n- two" {
		t.Fatalf("summary = %q", got)
	}
	if gotMethod != http.MethodPost || gotPath != "/v1/chat/completions" {
		t.Fatalf("request = %s %s", gotMethod, gotPath)
	}
	if gotAuth != "Bearer secret" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if gotBody.Model != "test-model" || len(gotBody.Messages) != 2 || gotBody.Messages[0].Role != "system" {
		t.Fatalf("body = %+v", gotBody)
	}
}

func TestOpenAICompatibleErrors(t *testing.T) {
	cases := []struct {
		status  int
		retryOK bool
	}{
		{http.StatusUnauthorized, false},
		{http.StatusTooManyRequests, false},
		{http.StatusInternalServerError, true},
	}
	for _, tc := range cases {
		code := tc.status
		client := newClient(t, func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "nope", code)
		})
		p := &OpenAICompatible{Client: client}
		_, err := p.Summarize(context.Background(), Config{BaseURL: "https://x.test/v1", Model: "m"}, "t", "b")
		if err == nil {
			t.Fatalf("status %d: expected error", tc.status)
		}
		if got := fetcher.IsHTTPStatus(err, code); got != true {
			t.Fatalf("status %d: not detected as HTTP error: %v", tc.status, err)
		}
	}
}

func TestOpenAICompatibleEmptyChoices(t *testing.T) {
	client := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[]}`))
	})
	p := &OpenAICompatible{Client: client}
	if _, err := p.Summarize(context.Background(), Config{BaseURL: "https://x.test/v1", Model: "m"}, "t", "b"); err == nil {
		t.Fatal("expected error for empty choices")
	}
}

func TestEndpointAppendsChatCompletions(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"https://api.deepseek.com/v1", "https://api.deepseek.com/v1/chat/completions"},
		{"https://api.deepseek.com/v1/", "https://api.deepseek.com/v1/chat/completions"},
		{"https://x/v1/chat/completions", "https://x/v1/chat/completions"},
	} {
		if got := endpoint(tc.in); got != tc.want {
			t.Errorf("endpoint(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestPlainTextPreservesStructureAndTruncates(t *testing.T) {
	text, truncated := PlainText(`<h1>Heading</h1><p>First paragraph.</p><ul><li>Item A</li><li>Item B</li></ul>`, 0)
	if truncated {
		t.Fatal("unexpected truncation")
	}
	if !strings.Contains(text, "Heading") || !strings.Contains(text, "First paragraph.") || !strings.Contains(text, "Item A") {
		t.Fatalf("flatten lost content: %q", text)
	}
	if strings.Contains(text, "<") {
		t.Fatalf("flatten kept tags: %q", text)
	}
	long, truncated := PlainText(`<p>`+strings.Repeat("字", 20)+`</p>`, 5)
	if !truncated || len([]rune(long)) != 5 {
		t.Fatalf("truncation = %q truncated=%v", long, truncated)
	}
	// A zero limit means no cap: text much longer than DefaultMaxChars passes
	// through whole.
	whole := strings.Repeat("字", DefaultMaxChars+100)
	unbounded, truncated := PlainText(`<p>`+whole+`</p>`, 0)
	if truncated || len([]rune(unbounded)) != len([]rune(whole)) {
		t.Fatalf("zero limit truncated to %d runes", len([]rune(unbounded)))
	}
}

func TestClampMaxChars(t *testing.T) {
	for _, tc := range []struct{ in, want int }{
		{0, 0}, {-5, 0}, {1, MinMaxChars}, {999, MinMaxChars}, {1000, 1000},
		{8000, 8000}, {DefaultMaxChars, DefaultMaxChars}, {DefaultMaxChars + 1, DefaultMaxChars},
	} {
		if got := ClampMaxChars(tc.in); got != tc.want {
			t.Errorf("ClampMaxChars(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestSystemPromptStatesOutputLanguage(t *testing.T) {
	for _, tc := range []struct{ language, want string }{
		{"zh-CN", "Simplified Chinese (简体中文)"},
		{"zh-TW", "Traditional Chinese (繁體中文)"},
		{"en", "Write the entire summary in English."},
		{Follow, "same language as the article text"},
		{"", "same language as the article text"},
	} {
		prompt := systemPrompt(tc.language)
		if !strings.Contains(prompt, tc.want) {
			t.Errorf("systemPrompt(%q) missing %q: %s", tc.language, tc.want, prompt)
		}
		if strings.Contains(prompt, "你是") {
			t.Errorf("systemPrompt(%q) should not use the old Chinese instructions", tc.language)
		}
	}
}

func TestConfigCacheKeyNormalizesLanguage(t *testing.T) {
	cfg := Config{Model: "m", Language: "zh-TW"}
	provider, model, version, language := cfg.CacheKey()
	if provider != "openai-compatible" || model != "m" || version != PromptVersion() || language != "zh-TW" {
		t.Fatalf("cache key = %s/%s/%d/%s", provider, model, version, language)
	}
	cfg.Language = ""
	if _, _, _, language := cfg.CacheKey(); language != Follow {
		t.Fatalf("empty language should normalize to follow, got %q", language)
	}
}
