package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/readermedia"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func readerTestAVIF(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/reader.avif")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestReaderAVIFDownloadDecodeAndLightbox(t *testing.T) {
	data := readerTestAVIF(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept"), "image/avif") || r.Header.Get("Referer") == "" {
			t.Error("AVIF download lost content negotiation or Referer")
		}
		w.Header().Set("Content-Type", "image/avif")
		_, _ = w.Write(data)
	}))
	defer server.Close()
	relay, err := readermedia.New(fetcher.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	fetched, err := relay.ReadImage(context.Background(), server.URL+"/image.avif", server.URL+"/article")
	if err != nil || !bytes.Equal(fetched, data) {
		t.Fatalf("AVIF media relay failed: %v", err)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(fetched))
	if err != nil || format != "avif" || config.Width != 32 || config.Height != 24 {
		t.Fatalf("AVIF is not registered with Go's image decoder: %+v %q %v", config, format, err)
	}
	v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Content: `<img src="/image.avif" alt="AVIF image">`}}
	v.prepareReader()
	v.media = newReaderMedia(nil)
	t.Cleanup(v.media.close)
	e := &readerMediaEntry{}
	if err := decodeReaderImage(fetched, e); err != nil {
		t.Fatal(err)
	}
	if e.width != 32 || e.height != 24 || e.decodedBytes != 32*24*4 || e.player != nil {
		t.Fatalf("AVIF dimensions or decoded budget incorrect: %+v", e)
	}
	v.media.entries["body/0"] = e
	tt := ui.NewTester(v.readerPane, 800, 600)
	picture, ok := tt.AccessByRole(ui.RoleButton, "AVIF image")
	if !ok || picture.Bounds.W != 32 || picture.Bounds.H != 24 {
		t.Fatalf("AVIF not rendered at its natural size: %+v", picture)
	}
	pixel := tt.Image().RGBAAt(int(picture.Bounds.X+16), int(picture.Bounds.Y+12))
	if pixel.R != 12 || pixel.G != 80 || pixel.B != 220 || pixel.A != 255 {
		t.Fatalf("AVIF pixels were not rendered: %+v", pixel)
	}
	if err := tt.Click("AVIF image"); err != nil || !v.lightboxOpen {
		t.Fatalf("AVIF did not open in the lightbox: %v", err)
	}
	tt.Wheel(300, 200, 0, -40)
	if v.lightboxScale != 1.25 {
		t.Fatal("AVIF lightbox did not zoom with the wheel")
	}
	tt.Key(0, ui.KeyEscape)
	if v.lightboxOpen || !tt.Focused("AVIF image") {
		t.Fatal("AVIF lightbox did not restore the article image's focus")
	}
}

func TestReaderAVIFRejectsOversizedAndDamagedImages(t *testing.T) {
	data := readerTestAVIF(t)
	ispe := bytes.Index(data, []byte("ispe"))
	if ispe < 0 || ispe+16 > len(data) {
		t.Fatal("AVIF fixture is missing its dimension property")
	}
	for _, size := range [][2]uint32{{4097, 4096}, {0xffffffff, 0xffffffff}, {0, 24}} {
		oversized := bytes.Clone(data)
		binary.BigEndian.PutUint32(oversized[ispe+8:ispe+12], size[0])
		binary.BigEndian.PutUint32(oversized[ispe+12:ispe+16], size[1])
		e := &readerMediaEntry{}
		if err := decodeReaderImage(oversized, e); err == nil || !strings.Contains(err.Error(), "16 megapixels") || e.image != nil {
			t.Fatalf("AVIF dimension guard failed for %v: err=%v entry=%+v", size, err, e)
		}
	}
	mdat := bytes.Index(data, []byte("mdat"))
	if mdat < 0 {
		t.Fatal("AVIF fixture is missing its encoded payload")
	}
	for _, fixture := range []struct {
		name string
		data []byte
	}{{"header-only", data[:32]}, {"missing-payload", data[:mdat+4]}, {"unsupported", []byte("unsupported binary\x00image")}} {
		t.Run(fixture.name, func(t *testing.T) {
			e := &readerMediaEntry{}
			if err := decodeReaderImage(fixture.data, e); err == nil || strings.Contains(err.Error(), "svg:") {
				t.Fatalf("damaged raster was accepted or incorrectly treated as SVG: err=%v entry=%+v", err, e)
			}
		})
	}
}

// Optional real-site regression samples stay outside the repository.
func TestReaderAVIFArticleSamples(t *testing.T) {
	directory := os.Getenv("CLIP_NATIVE_AVIF_SAMPLES")
	if directory == "" {
		t.Skip("set CLIP_NATIVE_AVIF_SAMPLES to check downloaded article images")
	}
	files, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, file := range files {
		if file.IsDir() || !strings.EqualFold(filepath.Ext(file.Name()), ".avif") {
			continue
		}
		count++
		t.Run(file.Name(), func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(directory, file.Name()))
			if err != nil {
				t.Fatal(err)
			}
			e := &readerMediaEntry{}
			if err := decodeReaderImage(data, e); err != nil {
				t.Fatal(err)
			}
			w, h := ui.ImageSize(e.image)
			if e.image == nil || w != e.width || h != e.height || w <= 0 || h <= 0 {
				t.Fatalf("AVIF dimensions were lost: image=%vx%v entry=%vx%v", w, h, e.width, e.height)
			}
			t.Logf("decoded %d bytes into %.0fx%.0f", len(data), w, h)
		})
	}
	if count == 0 {
		t.Fatal("no AVIF samples found")
	}
}
