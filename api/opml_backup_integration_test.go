package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/clip-rss/clip/internal/opmlbackup"
	"github.com/clip-rss/clip/internal/secret"
	"github.com/clip-rss/clip/internal/store"
	"github.com/clip-rss/clip/internal/webdav"
)

func TestCloudBackupTLSRoundtripRetentionAndEncryptedCredentials(t *testing.T) {
	var mu sync.Mutex
	files := map[string][]byte{"/dav/clip/opml/clip-feeds-20200101T000000-old.opml": []byte("old snapshot")}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok || user != "review" || password != "isolated-test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case "PUT":
			data, _ := io.ReadAll(r.Body)
			files[r.URL.Path] = data
			w.Header().Set("ETag", `"fixture"`)
			w.WriteHeader(http.StatusCreated)
		case "GET":
			data, ok := files[r.URL.Path]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(data)
		case "DELETE":
			delete(files, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		case "PROPFIND":
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusMultiStatus)
			fmt.Fprint(w, `<d:multistatus xmlns:d="DAV:">`)
			for path, data := range files {
				if strings.HasPrefix(path, r.URL.Path) {
					fmt.Fprintf(w, `<d:response><d:href>%s</d:href><d:propstat><d:prop><d:resourcetype/><d:getcontentlength>%d</d:getcontentlength><d:getlastmodified>Mon, 23 Nov 2026 00:00:00 GMT</d:getlastmodified></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`, path, len(data))
				}
			}
			fmt.Fprint(w, `</d:multistatus>`)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	db, err := store.OpenAt(filepath.Join(root, "clip.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cipher, err := secret.NewCipher(filepath.Join(root, ".synckey"))
	if err != nil {
		t.Fatal(err)
	}
	config := NewWebDAVConfigService(db, cipher)
	input := WebDAVInput{URL: server.URL + "/dav/", Username: "review", Password: "isolated-test-token"}
	if err := config.SaveWebDAVConfig(input); err != nil {
		t.Fatal(err)
	}
	persisted, err := db.GetWebDAVConfig()
	if err != nil || persisted.EncryptedPassword == input.Password || persisted.EncryptedPassword == "" {
		t.Fatal("password stored without encryption")
	}
	input.Password = ""
	if err := config.SaveWebDAVConfig(input); err != nil {
		t.Fatal(err)
	}
	view, err := config.GetWebDAVConfig()
	if err != nil || !view.HasPassword {
		t.Fatal("blank password discarded credentials")
	}
	creds, err := config.vault.Credentials()
	if err != nil || creds.Password != "isolated-test-token" {
		t.Fatal("credential roundtrip failed")
	}
	client, err := config.newClientWithOptions(creds, webdav.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatal(err)
	}
	remote := &webdavRemoteAdapter{client: client}
	feed := store.Feed{URL: "https://review.invalid/rss", Title: "Synthetic feed", Status: "paused"}
	if err := db.CreateFeed(&feed); err != nil {
		t.Fatal(err)
	}
	opml := NewOPMLServiceWithSaveDialog(db, nil, nil, nil)
	service := NewOPMLBackupService(db, config, opml)
	if err := service.SaveOPMLBackupConfig(opmlbackup.Config{Retention: 1}); err != nil {
		t.Fatal(err)
	}
	info, err := service.manager.Backup(context.Background(), remote)
	if err != nil {
		t.Fatal(err)
	}
	history, err := service.manager.List(context.Background(), remote)
	if err != nil || len(history) != 1 || history[0].ID != info.ID {
		t.Fatalf("retention/history: %+v/%v", history, err)
	}
	if err := db.DeleteFeed(feed.ID); err != nil {
		t.Fatal(err)
	}
	result, err := service.manager.Restore(context.Background(), remote, info.ID)
	if err != nil || result.Feeds != 1 {
		t.Fatalf("restore: %+v/%v", result, err)
	}
	result, err = service.manager.Restore(context.Background(), remote, info.ID)
	if err != nil || result.Skipped != 1 {
		t.Fatalf("dedup: %+v/%v", result, err)
	}
	if err := service.manager.Delete(context.Background(), remote, info.ID); err != nil {
		t.Fatal(err)
	}
	history, err = service.manager.List(context.Background(), remote)
	if err != nil || len(history) != 0 {
		t.Fatal("deleted snapshot remains")
	}
	if err := config.ClearWebDAVConfig(); err != nil {
		t.Fatal(err)
	}
	view, err = config.GetWebDAVConfig()
	if err != nil || view.HasPassword {
		t.Fatal("clear retained credentials")
	}
}
