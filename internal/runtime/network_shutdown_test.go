package runtime

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/store"
)

func TestCloseCancelsNetworkServicesBeforeClosingStore(t *testing.T) {
	for _, kind := range []string{"preview", "add", "refresh", "facade-refresh", "image", "changelog", "webdav", "opml"} {
		t.Run(kind, func(t *testing.T) {
			started := make(chan struct{})
			release := make(chan struct{})
			var once sync.Once
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				once.Do(func() { close(started) })
				select {
				case <-r.Context().Done():
				case <-release:
				}
			}))
			defer srv.Close()
			defer close(release)
			s, err := OpenServices(testPathsAt(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close(context.Background())
			feed := store.Feed{URL: srv.URL + "/rss", Title: "Fixture", Status: "active"}
			if err := s.Store.CreateFeed(&feed); err != nil {
				t.Fatal(err)
			}
			s.Business.System.ChangelogURL = srv.URL + "/changelog"
			if kind == "webdav" {
				settings, err := s.Store.GetSettings()
				if err != nil {
					t.Fatal(err)
				}
				settings.ProxyHost, settings.ProxyPort = "127.0.0.1", srv.Listener.Addr().(*net.TCPAddr).Port
				if err := s.Store.UpdateSettings(settings); err != nil {
					t.Fatal(err)
				}
			}
			finished := make(chan struct{})
			go func() {
				defer close(finished)
				switch kind {
				case "preview":
					_, _ = s.Business.Feeds.PreviewFeed(srv.URL)
				case "add":
					_, _ = s.Business.Feeds.AddFeed(srv.URL+"/new", 0)
				case "refresh":
					_, _ = s.Business.Feeds.ForceRefreshFeed(feed.ID)
				case "facade-refresh":
					_, _ = s.API().RefreshFeed(context.Background(), feed.ID)
				case "image":
					_, _ = s.Business.System.DownloadImage(srv.URL+"/image", srv.URL)
				case "changelog":
					_, _ = s.Business.System.FetchChangelog()
				case "opml":
					_, _ = s.Business.OPML.ImportOPMLFromURL(srv.URL)
				case "webdav":
					// The local server holds the HTTPS CONNECT request; no
					// insecure WebDAV or remote network connection is needed.
					_, _ = s.Business.WebDAV.TestWebDAVConnection(api.WebDAVInput{URL: "https://example.invalid/dav", Username: "fixture", Password: "fixture"})
				}
			}()
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("network operation did not start")
			}
			closed := make(chan error, 1)
			go func() { closed <- s.Close(context.Background()) }()
			select {
			case err := <-closed:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("runtime did not cancel/wait for network operation")
			}
			select {
			case <-finished:
			case <-time.After(time.Second):
				t.Fatal("operation survived runtime close")
			}
			if _, err := s.Store.ListFeeds(); err == nil {
				t.Fatal("runtime did not close store")
			}
		})
	}
}
