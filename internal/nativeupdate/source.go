// Package nativeupdate preserves Clip's GitHub Release + SHA256SUMS protocol
// without depending on a webview or the legacy update controller.
package nativeupdate

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/clip-rss/clip/internal/download"
	"golang.org/x/mod/semver"
)

var (
	ErrChecksum = errors.New("update checksum is missing or does not match")
	ErrAsset    = errors.New("no update asset for this platform")
)

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type Release struct {
	Version, Notes, URL string
	PublishedAt         time.Time
	Asset               Asset
	SHA256              string
	checksumURL         string
}

type Service struct {
	Client                                              *http.Client
	Endpoint, CurrentVersion, Platform, Arch, Directory string
}

func validateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"))) {
		return fmt.Errorf("invalid update URL")
	}
	return nil
}

func (s *Service) read(ctx context.Context, raw string, limit int64) ([]byte, error) {
	if err := validateURL(raw); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(data)) > limit {
		return nil, fmt.Errorf("update metadata is too large")
	}
	return data, err
}

func (s *Service) Check(ctx context.Context) (*Release, error) {
	if s.Client == nil {
		return nil, fmt.Errorf("update client unavailable")
	}
	data, err := s.read(ctx, s.Endpoint, 2<<20)
	if err != nil {
		return nil, err
	}
	var release struct {
		Tag         string    `json:"tag_name"`
		Body        string    `json:"body"`
		URL         string    `json:"html_url"`
		PublishedAt time.Time `json:"published_at"`
		Draft       bool      `json:"draft"`
		Prerelease  bool      `json:"prerelease"`
		Assets      []Asset   `json:"assets"`
	}
	if err := json.Unmarshal(data, &release); err != nil {
		return nil, err
	}
	version, current := versionTag(release.Tag), versionTag(s.CurrentVersion)
	if version == "" || current == "" {
		return nil, fmt.Errorf("invalid update version")
	}
	if release.Draft || release.Prerelease || semver.Prerelease(version) != "" || semver.Compare(version, current) <= 0 {
		return nil, nil
	}
	result := &Release{Version: strings.TrimPrefix(version, "v"), Notes: release.Body, URL: release.URL, PublishedAt: release.PublishedAt}
	for _, candidate := range release.Assets {
		if candidate.Name == "SHA256SUMS" {
			result.checksumURL = candidate.URL
			continue
		}
		if result.Asset.Name == "" && matchesAsset(candidate.Name, s.Platform, s.Arch) {
			result.Asset = candidate
		}
	}
	return result, nil
}

func (s *Service) PrepareDownload(ctx context.Context, release *Release) (*Release, error) {
	if release == nil || release.Asset.Name == "" {
		return nil, ErrAsset
	}
	if err := validateURL(release.Asset.URL); err != nil {
		return nil, err
	}
	if release.checksumURL == "" {
		return nil, ErrChecksum
	}
	if s.Client == nil {
		return nil, fmt.Errorf("update client unavailable")
	}
	checksums, err := s.read(ctx, release.checksumURL, 1<<20)
	if err != nil {
		return nil, err
	}
	digest, err := checksumFor(checksums, release.Asset.Name)
	if err != nil {
		return nil, err
	}
	prepared := *release
	prepared.SHA256 = digest
	return &prepared, nil
}

func versionTag(value string) string {
	value = "v" + strings.TrimPrefix(strings.TrimSpace(value), "v")
	if !semver.IsValid(value) {
		return ""
	}
	return value
}

func matchesAsset(name, platform, arch string) bool {
	if !safeName(name) {
		return false
	}
	name = strings.ToLower(name)
	validType := strings.HasSuffix(name, ".zip") || strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".exe") || strings.HasSuffix(name, ".dmg") || strings.HasSuffix(name, ".pkg")
	if !validType || !strings.Contains(name, platform) {
		return false
	}
	if platform == "darwin" && strings.Contains(name, "universal") {
		return true
	}
	if strings.Contains(name, arch) {
		return true
	}
	return arch == "amd64" && (strings.Contains(name, "x86_64") || strings.Contains(name, "x64")) || arch == "arm64" && strings.Contains(name, "aarch64")
}

func safeName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\:\x00")
}

func checksumFor(data []byte, name string) (string, error) {
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	var found string
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != name {
			continue
		}
		digest, err := hex.DecodeString(fields[0])
		if err != nil || len(digest) != sha256.Size {
			return "", ErrChecksum
		}
		value := strings.ToLower(fields[0])
		if found != "" && found != value {
			return "", ErrChecksum
		}
		found = value
	}
	if scanner.Err() != nil || found == "" {
		return "", ErrChecksum
	}
	return found, nil
}

func (s *Service) Download(ctx context.Context, release *Release, progress func(int64, int64)) (string, error) {
	if s.Client == nil {
		return "", fmt.Errorf("update client unavailable")
	}
	if release == nil || !safeName(release.Asset.Name) || len(release.SHA256) != 64 {
		return "", ErrChecksum
	}
	if err := validateURL(release.Asset.URL); err != nil {
		return "", err
	}
	if release.Asset.Size < 0 || release.Asset.Size > 2<<30 {
		return "", fmt.Errorf("update asset exceeds size limit")
	}
	if _, err := hex.DecodeString(release.SHA256); err != nil {
		return "", ErrChecksum
	}
	if err := os.MkdirAll(s.Directory, 0700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(s.Directory, ".clip-download-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, release.Asset.Name)
	file, err := os.OpenFile(path+".part", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		s.Cleanup(path)
		return "", err
	}
	hash := sha256.New()
	err = download.Download(ctx, s.Client, release.Asset.URL, release.Asset.Size, &limitedWriter{writer: io.MultiWriter(file, hash), remaining: 2 << 30}, progress)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil && hex.EncodeToString(hash.Sum(nil)) != release.SHA256 {
		err = ErrChecksum
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		err = os.Rename(path+".part", path)
	}
	if err != nil {
		s.Cleanup(path)
		return "", err
	}
	return path, nil
}

type limitedWriter struct {
	writer    io.Writer
	remaining int64
}

func (w *limitedWriter) Write(data []byte) (int, error) {
	if int64(len(data)) > w.remaining {
		return 0, fmt.Errorf("update asset exceeds size limit")
	}
	n, err := w.writer.Write(data)
	w.remaining -= int64(n)
	return n, err
}

func (s *Service) Cleanup(path string) {
	root, err := filepath.Abs(s.Directory)
	if err != nil {
		return
	}
	dir, err := filepath.Abs(filepath.Dir(path))
	if err != nil || filepath.Dir(dir) != root || !strings.HasPrefix(filepath.Base(dir), ".clip-download-") {
		return
	}
	_ = os.RemoveAll(dir)
}

// Verify rechecks a staged installer immediately before handing it to the OS.
// Chunked reads keep window and application cancellation responsive.
func Verify(ctx context.Context, path, expected string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	buffer := make([]byte, 128<<10)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := file.Read(buffer)
		if n > 0 {
			_, _ = hash.Write(buffer[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != expected {
		return ErrChecksum
	}
	return nil
}
