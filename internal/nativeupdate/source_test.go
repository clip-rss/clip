package nativeupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func digest(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }

func TestVerifyStagedInstaller(t *testing.T) {
	payload := []byte(strings.Repeat("installer", 20000))
	path := filepath.Join(t.TempDir(), "setup.exe")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Verify(context.Background(), path, digest(payload)); err != nil {
		t.Fatal(err)
	}
	if err := Verify(context.Background(), path, digest([]byte("changed"))); !errors.Is(err, ErrChecksum) {
		t.Fatalf("changed installer accepted: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Verify(ctx, path, digest(payload)); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled verification continued: %v", err)
	}
}

func TestReleaseCheckAndVerifiedDownload(t *testing.T) {
	payload := []byte("MZ native update fixture")
	var checksumRequests atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v0.10.0", "body": "release notes", "published_at": "2026-11-30T14:30:00Z", "html_url": "https://github.com/clip-rss/clip/releases/tag/v0.10.0", "assets": []Asset{
				{Name: "clip-windows-amd64.exe", URL: server.URL + "/asset", Size: int64(len(payload))}, {Name: "SHA256SUMS", URL: server.URL + "/sums"},
			}})
		case "/sums":
			checksumRequests.Add(1)
			fmt.Fprintln(w, digest(payload)+"  clip-windows-amd64.exe")
		case "/asset":
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	s := &Service{Client: server.Client(), Endpoint: server.URL + "/latest", CurrentVersion: "0.9.0", Platform: "windows", Arch: "amd64", Directory: t.TempDir()}
	release, err := s.Check(context.Background())
	if err != nil || release == nil || release.Version != "0.10.0" || release.Notes != "release notes" || release.PublishedAt.Format("2006-01-02") != "2026-11-30" {
		t.Fatalf("check: %+v/%v", release, err)
	}
	if checksumRequests.Load() != 0 || release.SHA256 != "" {
		t.Fatal("a metadata check requested the checksum before download")
	}
	prepared, err := s.PrepareDownload(context.Background(), release)
	if err != nil || prepared == nil || prepared.SHA256 != digest(payload) || release.SHA256 != "" || checksumRequests.Load() != 1 {
		t.Fatalf("prepare download: %+v/%v", prepared, err)
	}
	var progressed int64
	path, err := s.Download(context.Background(), prepared, func(done, total int64) { progressed = done })
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(payload) || progressed != int64(len(payload)) {
		t.Fatalf("download: %q/%d/%v", got, progressed, err)
	}
	if _, err := os.Stat(path + ".part"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unverified temporary file survived")
	}
	s.Cleanup(path)
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("owned download not removed")
	}
	keep := filepath.Join(s.Directory, "keep")
	_ = os.WriteFile(keep, payload, 0600)
	s.Cleanup(keep)
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("cleanup touched unrelated file")
	}
}

func TestReleaseIgnoresOldDraftAndPrerelease(t *testing.T) {
	for _, tc := range []struct {
		tag        string
		draft, pre bool
	}{{"v0.8.0", false, false}, {"v0.9.0", false, false}, {"v0.10.0", true, false}, {"v0.10.0", false, true}, {"v0.10.0-beta.1", false, false}} {
		t.Run(tc.tag+fmt.Sprint(tc.draft, tc.pre), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": tc.tag, "draft": tc.draft, "prerelease": tc.pre})
			}))
			defer server.Close()
			s := &Service{Client: server.Client(), Endpoint: server.URL, CurrentVersion: "0.9.0"}
			release, err := s.Check(context.Background())
			if err != nil || release != nil {
				t.Fatalf("should ignore: %+v/%v", release, err)
			}
		})
	}
}

func TestDownloadChecksumAndCancelLeaveNoPayload(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelled), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("wrong file")) }))
			defer server.Close()
			s := &Service{Client: server.Client(), Directory: t.TempDir()}
			release := &Release{Asset: Asset{Name: "clip-windows-amd64.exe", URL: server.URL}, SHA256: digest([]byte("expected"))}
			if cancelled {
				cancel()
			}
			path, err := s.Download(ctx, release, nil)
			if path != "" || err == nil {
				t.Fatalf("unsafe success: %s/%v", path, err)
			}
			if !cancelled && !errors.Is(err, ErrChecksum) {
				t.Fatalf("lost verification error: %v", err)
			}
			files, _ := os.ReadDir(s.Directory)
			if len(files) != 0 {
				t.Fatal("failed download left files")
			}
		})
	}
}

func TestChecksumAndAssetRules(t *testing.T) {
	good := strings.Repeat("a", 64)
	for _, tc := range []struct {
		data  string
		valid bool
	}{{good + "  clip.zip", true}, {good + " *clip.zip", true}, {good + "  other.zip", false}, {"bad  clip.zip", false}, {good + "  clip.zip\n" + strings.Repeat("b", 64) + "  clip.zip", false}} {
		_, err := checksumFor([]byte(tc.data), "clip.zip")
		if (err == nil) != tc.valid {
			t.Errorf("%q: %v", tc.data, err)
		}
	}
	for _, tc := range []struct {
		name, platform, arch string
		valid                bool
	}{{"clip-windows-amd64.zip", "windows", "amd64", true}, {"Clip-windows-amd64.zip", "windows", "amd64", true}, {"clip-windows-arm64.zip", "windows", "amd64", false}, {"../clip-windows-amd64.exe", "windows", "amd64", false}, {"clip-darwin-universal.tar.gz", "darwin", "arm64", true}} {
		if matchesAsset(tc.name, tc.platform, tc.arch) != tc.valid {
			t.Errorf("asset %s", tc.name)
		}
	}
	for _, raw := range []string{"file:///tmp/update", "http://example.com/a", "https://user:secret@example.com/a"} {
		if validateURL(raw) == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
