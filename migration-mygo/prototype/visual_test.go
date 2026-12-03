package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Explicit visual evidence generation, separate from normal regression runs.
// These are headless renderer frames, not native-window or high-DPI acceptance.
func TestReaderVisualEvidence(t *testing.T) {
	if os.Getenv("CLIP_PROBE_SCREENSHOTS") != "1" {
		t.Skip("set CLIP_PROBE_SCREENSHOTS=1 to capture renderer frames")
	}
	dir := filepath.Join("output", "phase01-article-media-screenshots")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"document", "markdown", "help", "imported-full", "local-images", "table-structure"} {
		t.Run(name, func(t *testing.T) {
			s := newReaderState()
			defer s.cancelImages()
			if name == "table-structure" {
				for i, filename := range s.names {
					if filename == "09-table-structure.html" {
						s.selectArticle(i)
						break
					}
				}
			}
			if name == "local-images" {
				bridge, err := newMediaBridgeWithClient(imageTestClient())
				if err != nil {
					t.Fatal(err)
				}
				defer bridge.close()
				s.addLocalImageSample(bridge.fixture.URL)
				s.selectArticle(len(s.articles) - 1)
				for i := range s.blocks {
					if s.blocks[i].Kind == "img" {
						s.loadImage(i)
						waitImageResult(t, s)
						s.applyImageResults()
					}
				}
			}
			if name == "markdown" {
				s.mode = 1
			}
			if name == "help" {
				s.helpOpen = true
			}
			if name == "imported-full" {
				in, err := loadReaderInput("samples/article-input.json")
				if err != nil {
					t.Fatal(err)
				}
				in.UseFullContent = true
				s.names = append(s.names, "导入文章（只读）")
				s.articles = append(s.articles, in)
				s.selectArticle(len(s.articles) - 1)
			}
			tt := ui.NewTester(s.view, 1200, 800)
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			closeErr := f.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("save frame: %v / %v", err, closeErr)
			}
		})
	}
}
