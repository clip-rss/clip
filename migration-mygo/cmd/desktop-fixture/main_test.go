package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/clip-rss/clip/internal/nativeupdate"
)

func TestFixtureReleaseIsDownloadableAndVerified(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "clip.exe")
	data := []byte("MZ fixture")
	_ = os.WriteFile(binary, data, 0600)
	server := httptest.NewUnstartedServer(nil)
	defer server.Close()
	sum := sha256.Sum256(data)
	server.Config.Handler = fixtureHandler("http://"+server.Listener.Addr().String(), binary, int64(len(data)), hex.EncodeToString(sum[:]))
	server.Start()
	s := nativeupdate.Service{Client: server.Client(), Endpoint: server.URL + "/updates/latest", CurrentVersion: "0.9.0", Platform: "windows", Arch: "amd64", Directory: filepath.Join(root, "downloads")}
	release, err := s.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := s.PrepareDownload(context.Background(), release)
	if err != nil {
		t.Fatal(err)
	}
	path, err := s.Download(context.Background(), prepared, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(data) {
		t.Fatal("wrong payload")
	}
}
