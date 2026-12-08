package main

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/fetcher"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

type feedbackTransport func(*http.Request) (*http.Response, error)

func (f feedbackTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAsyncFeedbackFailureRetryAndCanceledQueuedResult(t *testing.T) {
	root := t.TempDir()
	services, err := clipruntime.OpenServices(clipruntime.Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")})
	if err != nil {
		t.Fatal(err)
	}
	defer services.Close(context.Background())
	client := &http.Client{Transport: feedbackTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("fixture catalog failure") })}
	services.Business.Fonts = api.NewFontServiceWithPlatform(fetcher.NewClient(fetcher.WithHTTPClient(client)), client, api.FontPlatform{Directory: filepath.Join(root, "fonts")})
	view, err := newRuntimeView(services)
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 8)
	view.requests = clipruntime.NewReaderRequests(context.Background(), services, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, apply func()) error { queue <- apply; return nil }})
	defer view.requests.Close()
	next := func() func() {
		t.Helper()
		select {
		case apply := <-queue:
			return apply
		case <-time.After(5 * time.Second):
			t.Fatal("async result missing")
			return nil
		}
	}
	tt := ui.NewTester(func(c *ui.Context) {
		view.render(c)
		view.settingsDialog(c)
	}, 1200, 800)
	view.interactions.settingsOpen = true
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	if err := tt.Click(view.text("settings.data.title")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click(view.text("settings.fonts.title")); err != nil {
		t.Fatal(err)
	}
	if !view.fontLoading {
		t.Fatal("font request did not disable duplicates")
	}
	queued := next()
	if err := tt.Click(view.text("native.cancelFont")); err != nil {
		t.Fatal(err)
	}
	queued()
	tt.Frame()
	if view.fontLoading || view.status != "" || !tt.HasText(view.text("native.fontCanceled")) {
		t.Fatal("canceled queued error replaced cancellation feedback")
	}
	if err := tt.Click(view.text("settings.fonts.title")); err != nil {
		t.Fatal(err)
	}
	next()()
	tt.Frame()
	if view.fontLoading || !strings.Contains(view.status, "fixture catalog failure") || !tt.HasText(view.status) {
		t.Fatal("font failure did not clear busy state and display error")
	}
	if _, ok := tt.AccessByRole(ui.RoleAlert, view.status); !ok {
		t.Fatal("font failure was not exposed as an accessibility alert")
	}
	feed := store.Feed{URL: "https://example.test/rss", Title: "Fixture", Status: "paused"}
	view.interactions.settingsOpen = false
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	if err := services.Store.CreateFeed(&feed); err != nil {
		t.Fatal(err)
	}
	item := store.Item{FeedID: feed.ID, Title: "No original URL", Content: "RSS content retained"}
	if err := services.Store.CreateItem(&item); err != nil {
		t.Fatal(err)
	}
	view.selected = &item
	view.interactions.focusMode = true
	tt.Frame()
	for attempt := 0; attempt < 2; attempt++ {
		if err := tt.Click(view.text("reader.fullText.fetch")); err != nil {
			t.Fatal(err)
		}
		if !view.fullLoading {
			t.Fatal("full text request did not enter busy state")
		}
		next()()
		tt.Frame()
		if view.fullLoading || view.status == "" || !tt.HasText(view.status) {
			t.Fatal("full text failure did not expose retryable error in focus layout")
		}
	}
	saved, err := services.Store.GetItem(item.ID)
	if err != nil || saved.Content != item.Content || saved.FullContent != "" {
		t.Fatal("failed extraction changed RSS content")
	}
}
