// desktop-fixture serves deterministic native font and update review assets.
// It only listens on loopback, and never modifies a profile or an executable.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"github.com/clip-rss/clip/api"
	"golang.org/x/image/font/gofont/goregular"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:0", "loopback listener")
	binary := flag.String("binary", "", "review executable served as the test update")
	flag.Parse()
	if err := serve(*listen, *binary); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func serve(address, binary string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return fmt.Errorf("fixture listener must use a loopback IP")
	}
	file, err := os.Open(binary)
	if err != nil {
		return err
	}
	sum := sha256.New()
	size, err := io.Copy(sum, file)
	_ = file.Close()
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	origin := "http://" + listener.Addr().String()
	fmt.Println("Desktop review:", origin)
	server := &http.Server{Handler: fixtureHandler(origin, binary, size, hex.EncodeToString(sum.Sum(nil))), ReadHeaderTimeout: 5 * time.Second}
	return server.Serve(listener)
}

func fixtureHandler(origin, binary string, size int64, checksum string) http.Handler {
	var mode atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/control", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var input struct {
			Mode string `json:"mode"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&input) != nil {
			http.Error(w, "invalid control", 400)
			return
		}
		switch input.Mode {
		case "ok":
			mode.Store(0)
		case "none":
			mode.Store(1)
		case "bad":
			mode.Store(2)
		case "slow":
			mode.Store(3)
		case "error":
			mode.Store(4)
		default:
			http.Error(w, "invalid mode", 400)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/updates/latest", func(w http.ResponseWriter, r *http.Request) {
		if mode.Load() == 4 {
			http.Error(w, "synthetic server failure", 503)
			return
		}
		version := "v0.10.0"
		if mode.Load() == 1 {
			version = "v0.9.0"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": version, "body": "Phase 06 local update fixture / 阶段06本地更新样本", "html_url": "https://github.com/clip-rss/clip/releases/latest", "assets": []apiUpdateAsset{{"clip-windows-amd64.exe", origin + "/updates/asset", size}, {"SHA256SUMS", origin + "/updates/sums", 0}}})
	})
	mux.HandleFunc("/updates/sums", func(w http.ResponseWriter, r *http.Request) {
		value := checksum
		if mode.Load() == 2 {
			value = hex.EncodeToString(make([]byte, 32))
		}
		fmt.Fprintln(w, value+"  clip-windows-amd64.exe")
	})
	mux.HandleFunc("/updates/asset", func(w http.ResponseWriter, r *http.Request) {
		if mode.Load() != 3 {
			http.ServeFile(w, r, binary)
			return
		}
		input, err := os.Open(binary)
		if err != nil {
			http.Error(w, "asset missing", 500)
			return
		}
		defer input.Close()
		w.Header().Set("Content-Length", fmt.Sprint(size))
		buffer := make([]byte, 32<<10)
		for {
			n, err := input.Read(buffer)
			if n > 0 {
				if _, writeErr := w.Write(buffer[:n]); writeErr != nil {
					return
				}
				w.(http.Flusher).Flush()
			}
			if err != nil {
				return
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	})
	fontSum := sha256.Sum256(goregular.TTF)
	mux.HandleFunc("/fonts/catalog", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(api.FontCatalog{Version: 1, Release: "phase06", Fonts: []api.FontDef{{ID: "review-go-regular", Name: "Go Regular · 验证字体", Family: "Go", Version: "1.0", License: "BSD-3-Clause", Preview: "preview.png", URL: origin + "/fonts/assets", Files: []api.FontFile{{File: "Go-Regular.ttf", Weight: 400, Format: "ttf", Size: int64(len(goregular.TTF)), SHA256: hex.EncodeToString(fontSum[:])}}}}})
	})
	mux.HandleFunc("/fonts/assets/Go-Regular.ttf", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "font/ttf")
		_, _ = w.Write(goregular.TTF)
	})
	mux.HandleFunc("/fonts/preview.png", func(w http.ResponseWriter, r *http.Request) {
		preview := image.NewRGBA(image.Rect(0, 0, 560, 140))
		for y := 0; y < 140; y++ {
			for x := 0; x < 560; x++ {
				preview.Set(x, y, color.RGBA{uint8(40 + x/4), uint8(110 + y/2), 160, 255})
			}
		}
		w.Header().Set("Content-Type", "image/png")
		_ = png.Encode(w, preview)
	})
	return mux
}

type apiUpdateAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}
