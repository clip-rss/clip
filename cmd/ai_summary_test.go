package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/store"
	"github.com/clip-rss/clip/internal/summary"
	"github.com/egoist/mygo/ui"
)

// aiFixture wires a runtimeView whose Summary service talks to a local server.
func aiFixture(t *testing.T, handler http.HandlerFunc) (*runtimeView, *store.Item, func()) {
	t.Helper()
	v, next := actionFixture(t)
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client := &http.Client{Transport: rewriteSummaryTransport{target: srv.URL, base: srv.Client().Transport}}
	v.services.Business.Summary = api.NewSummaryService(v.services.Store,
		&summary.OpenAICompatible{Client: fetcher.NewClient(fetcher.WithHTTPClient(client))}, v.services.Cipher)
	v.refreshSummaryConfig()
	item := v.items[0]
	return v, &item, next
}

type rewriteSummaryTransport struct {
	target string
	base   http.RoundTripper
}

func (r rewriteSummaryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	copy := req.Clone(req.Context())
	copy.URL.Scheme = "http"
	copy.URL.Host = strings.TrimPrefix(r.target, "http://")
	return r.base.RoundTrip(copy)
}

func TestAISummaryButtonDisabledUntilConfiguredAndGeneratesCard(t *testing.T) {
	v, item, next := aiFixture(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"- first point\n- second point"}}]}`))
	})
	if v.ai.configured {
		t.Fatal("summary should start unconfigured")
	}
	v.selected = item
	// Pin the reader column wide so the toolbar renders inline actions instead
	// of folding them into the compact menu.
	v.readerWidth = 1000
	tt := ui.NewTester(func(c *ui.Context) { v.readerPane(c) }, 1400, 800)
	tt.Frame()
	button, ok := tt.AccessByRole(ui.RoleButton, v.text("reader.ai.action"))
	if !ok {
		t.Fatal("AI action missing from the inline toolbar")
	}
	if !button.Disabled {
		t.Fatal("AI button should be disabled when unconfigured")
	}

	// Configure and regenerate.
	if err := v.services.Business.Summary.SaveSummaryConfig(api.SummaryConfigInput{BaseURL: "https://api.example.test/v1", Model: "m", Language: "en"}); err != nil {
		t.Fatal(err)
	}
	v.refreshSummaryConfig()
	if !v.ai.configured {
		t.Fatal("summary should now be configured")
	}
	v.interactions.focusMode = false
	v.readerWidth = 1000
	tt.Frame()
	button, ok = tt.AccessByRole(ui.RoleButton, v.text("reader.ai.action"))
	if !ok || button.Disabled {
		t.Fatal("AI button should be enabled when configured")
	}
	if err := tt.Click(v.text("reader.ai.action")); err != nil {
		t.Fatal(err)
	}
	if !v.ai.loading || !v.ai.visible {
		t.Fatal("click should start loading and reveal the card")
	}
	next()
	tt.Frame()
	if v.ai.loading || v.ai.err != "" || !strings.Contains(v.ai.text, "first point") {
		t.Fatalf("summary not applied: %+v", v.ai)
	}
	if !tt.HasText("first point") {
		t.Fatal("card did not render the summary text")
	}
}

func TestAISummarySelectionSwitchCancelsAndClears(t *testing.T) {
	v, item, next := aiFixture(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"- point"}}]}`))
	})
	if err := v.services.Business.Summary.SaveSummaryConfig(api.SummaryConfigInput{BaseURL: "https://api.example.test/v1", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	v.refreshSummaryConfig()
	v.selected = item
	v.generateAISummary(false)
	// Switch article before the result lands.
	other := v.items[1]
	v.trackAISelection(other.ID)
	v.ai.loading = false
	_ = next
	if v.ai.visible || v.ai.text != "" {
		t.Fatalf("switching articles should clear the card: %+v", v.ai)
	}
}

func TestAISummaryCacheHitShowsCachedBadgeAndModelTitle(t *testing.T) {
	var calls int
	v, item, next := aiFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"- cached point"}}]}`))
	})
	if err := v.services.Business.Summary.SaveSummaryConfig(api.SummaryConfigInput{BaseURL: "https://api.example.test/v1", Model: "deepseek-chat", Language: "en"}); err != nil {
		t.Fatal(err)
	}
	v.refreshSummaryConfig()
	if v.ai.model != "deepseek-chat" {
		t.Fatalf("config model not tracked: %q", v.ai.model)
	}
	v.selected = item
	v.generateAISummary(false)
	next()
	if v.ai.cached || calls != 1 {
		t.Fatalf("first generate should be fresh: cached=%t calls=%d", v.ai.cached, calls)
	}
	// A fresh request for the same article hits the stored cache.
	v.generateAISummary(false)
	next()
	if !v.ai.cached || calls != 1 {
		t.Fatalf("second generate should hit cache: cached=%t calls=%d", v.ai.cached, calls)
	}
	// Switching articles clears the card but keeps the model title.
	other := v.items[1]
	v.trackAISelection(other.ID)
	if v.ai.visible || v.ai.text != "" || v.ai.model != "deepseek-chat" {
		t.Fatalf("reset should keep only the model: %+v", v.ai)
	}
	tt := ui.NewTester(func(c *ui.Context) { v.readerPane(c) }, 1400, 800)
	v.selected = item
	v.ai = aiSummaryState{itemID: item.ID, text: "- cached point", cached: true, visible: true, configured: true, model: "deepseek-chat"}
	tt.Frame()
	if !tt.HasText("deepseek-chat") || !tt.HasText(v.text("reader.ai.cached")) {
		t.Fatal("card title should show the model and the cached badge")
	}
}

func TestAISummaryErrorShowsInCard(t *testing.T) {
	v, item, next := aiFixture(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "denied", http.StatusUnauthorized)
	})
	if err := v.services.Business.Summary.SaveSummaryConfig(api.SummaryConfigInput{BaseURL: "https://api.example.test/v1", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	v.refreshSummaryConfig()
	v.selected = item
	v.generateAISummary(false)
	next()
	if v.ai.err == "" || v.ai.loading {
		t.Fatalf("expected an error in the card: %+v", v.ai)
	}
	if !strings.Contains(v.ai.err, "API Key") {
		t.Fatalf("error not localized to auth: %q", v.ai.err)
	}
}
