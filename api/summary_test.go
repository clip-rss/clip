package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/secret"
	"github.com/clip-rss/clip/internal/store"
	"github.com/clip-rss/clip/internal/summary"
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

func summaryTestService(t *testing.T, handler http.HandlerFunc) (*SummaryService, *store.Store, *secret.Cipher) {
	t.Helper()
	st := newTestStore(t)
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client := &http.Client{Transport: rewriteTransport{target: srv.URL, base: srv.Client().Transport}}
	fc := fetcher.NewClient(fetcher.WithHTTPClient(client))
	cipher, err := secret.NewCipher(t.TempDir() + "/.synckey")
	if err != nil {
		t.Fatal(err)
	}
	svc := NewSummaryService(st, &summary.OpenAICompatible{Client: fc}, cipher)
	return svc, st, cipher
}

func seedSummaryArticle(t *testing.T, st *store.Store) int64 {
	t.Helper()
	feed := &store.Feed{URL: "https://a.example/rss", Title: "A", Status: "paused"}
	if err := st.CreateFeed(feed); err != nil {
		t.Fatal(err)
	}
	item := &store.Item{FeedID: feed.ID, URL: "https://a.example/1", Title: "Title",
		Content: "<p>RSS body paragraph.</p>", PublishedAt: time.Now()}
	if err := st.CreateItem(item); err != nil {
		t.Fatal(err)
	}
	return item.ID
}

func TestSummaryConfigRoundTripEncryptsKey(t *testing.T) {
	svc, st, _ := summaryTestService(t, func(w http.ResponseWriter, r *http.Request) {})
	if err := svc.SaveSummaryConfig(SummaryConfigInput{BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-chat", Language: "zh", MaxChars: 8000, APIKey: "sk-secret"}); err != nil {
		t.Fatal(err)
	}
	view, err := svc.GetSummaryConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !view.HasAPIKey || view.Model != "deepseek-chat" {
		t.Fatalf("view = %+v", view)
	}
	// The stored JSON must not contain the plaintext key.
	var raw storedSummaryConfig
	ok, err := st.GetJSONSetting(aiSummaryKey, &raw)
	if err != nil || !ok {
		t.Fatalf("read raw: ok=%v err=%v", ok, err)
	}
	if strings.Contains(raw.EncryptedKey, "sk-secret") || raw.EncryptedKey == "" {
		t.Fatalf("key not encrypted: %q", raw.EncryptedKey)
	}
	// Keeping the key blank preserves the encrypted value.
	if err := svc.SaveSummaryConfig(SummaryConfigInput{BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-chat", Language: "zh"}); err != nil {
		t.Fatal(err)
	}
	var second storedSummaryConfig
	_, _ = st.GetJSONSetting(aiSummaryKey, &second)
	if second.EncryptedKey != raw.EncryptedKey {
		t.Fatal("blank key should preserve the stored ciphertext")
	}
}

// TestSummaryConfigMaxCharsZeroMeansUnlimited pins the save/read rules: 0 is
// preserved as "no cap", small positive values are raised to the minimum, and
// anything above the default is capped.
func TestSummaryConfigMaxCharsZeroMeansUnlimited(t *testing.T) {
	svc, _, _ := summaryTestService(t, func(w http.ResponseWriter, r *http.Request) {})
	save := func(maxChars int) SummaryConfigView {
		t.Helper()
		if err := svc.SaveSummaryConfig(SummaryConfigInput{BaseURL: "https://api.deepseek.com/v1", Model: "m", MaxChars: maxChars}); err != nil {
			t.Fatal(err)
		}
		view, err := svc.GetSummaryConfig()
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	if view := save(0); view.MaxChars != 0 {
		t.Fatalf("0 not preserved as unlimited: %+v", view)
	}
	if view := save(500); view.MaxChars != summary.MinMaxChars {
		t.Fatalf("500 clamped to %d, want %d", view.MaxChars, summary.MinMaxChars)
	}
	if view := save(summary.DefaultMaxChars + 5000); view.MaxChars != summary.DefaultMaxChars {
		t.Fatalf("oversized cap clamped to %d, want %d", view.MaxChars, summary.DefaultMaxChars)
	}
	// Unlimited survives a read of the runtime config too.
	if err := svc.SaveSummaryConfig(SummaryConfigInput{BaseURL: "https://api.deepseek.com/v1", Model: "m", MaxChars: 0}); err != nil {
		t.Fatal(err)
	}
	cfg, configured, err := svc.SummaryConfig()
	if err != nil || !configured || cfg.MaxChars != 0 {
		t.Fatalf("runtime config = %+v configured=%v err=%v", cfg, configured, err)
	}
}

func TestSummaryGenerateUsesFullContentThenCaches(t *testing.T) {
	var calls int
	var userText string
	svc, st, _ := summaryTestService(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body struct {
			Messages []struct{ Role, Content string } `json:"messages"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		if len(body.Messages) == 2 {
			userText = body.Messages[1].Content
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"- point one\n- point two"}}]}`))
	})
	if err := svc.SaveSummaryConfig(SummaryConfigInput{BaseURL: "https://api.deepseek.com/v1", Model: "m", Language: "en"}); err != nil {
		t.Fatal(err)
	}
	id := seedSummaryArticle(t, st)

	result, err := svc.Generate(id, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "- point one\n- point two" || result.Cached || calls != 1 {
		t.Fatalf("first generate = %+v calls=%d", result, calls)
	}
	if !strings.Contains(userText, "RSS body paragraph.") {
		t.Fatalf("prompt missing article text: %q", userText)
	}

	// Second call hits the cache without another request.
	cached, err := svc.Generate(id, false)
	if err != nil || !cached.Cached || calls != 1 {
		t.Fatalf("cache hit = %+v calls=%d", cached, calls)
	}
	// force regenerates.
	if _, err := svc.Generate(id, true); err != nil || calls != 2 {
		t.Fatalf("force = calls=%d err=%v", calls, err)
	}
}

func TestSummaryGenerateRejectsUnconfigured(t *testing.T) {
	svc, st, _ := summaryTestService(t, func(w http.ResponseWriter, r *http.Request) {})
	id := seedSummaryArticle(t, st)
	if _, err := svc.Generate(id, false); err == nil {
		t.Fatal("expected not-configured error")
	}
}

func TestSummaryGenerateMapsAuthError(t *testing.T) {
	svc, st, _ := summaryTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "denied", http.StatusUnauthorized)
	})
	if err := svc.SaveSummaryConfig(SummaryConfigInput{BaseURL: "https://api.deepseek.com/v1", Model: "m", APIKey: "bad"}); err != nil {
		t.Fatal(err)
	}
	id := seedSummaryArticle(t, st)
	_, err := svc.Generate(id, false)
	if err == nil {
		t.Fatal("expected auth error")
	}
	if !errors.Is(err, context.Canceled) && !strings.Contains(err.Error(), "API Key") {
		t.Fatalf("unexpected error text: %v", err)
	}
}

func TestSummarySaveValidatesURL(t *testing.T) {
	svc, _, _ := summaryTestService(t, func(w http.ResponseWriter, r *http.Request) {})
	for _, input := range []SummaryConfigInput{
		{BaseURL: "", Model: "m"},
		{BaseURL: "not a url", Model: "m"},
		{BaseURL: "ftp://example.com", Model: "m"},
		{BaseURL: "https://ok.example/v1", Model: ""},
	} {
		if err := svc.SaveSummaryConfig(input); err == nil {
			t.Errorf("expected validation error for %+v", input)
		}
	}
}

func TestSummaryInputPrefersFullContent(t *testing.T) {
	item := &store.Item{Title: "T", Content: "<p>rss body</p>", FullContent: "<p>extracted full body</p>"}
	text, source, _ := summaryInput(item, 0)
	if source != "full" || !strings.Contains(text, "extracted full body") {
		t.Fatalf("preferred = %s %q", source, text)
	}
	item.FullContent = ""
	if text, source, _ := summaryInput(item, 0); source != "content" || !strings.Contains(text, "rss body") {
		t.Fatalf("fallback to content = %s %q", source, text)
	}
}
