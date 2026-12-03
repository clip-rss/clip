package main

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestImageCompletionAboveViewportKeepsVisibleParagraph(t *testing.T) {
	testImageReflow(t, `<img src="/image.png">`)
}

func TestNestedTableImageCompletionKeepsVisibleParagraph(t *testing.T) {
	testImageReflow(t, `<table><tr><td><table><tr><td><img src="/image.png"></td></tr></table></td><td>neighbor</td></tr></table>`)
}

func testImageReflow(t *testing.T, imageHTML string) {
	t.Helper()
	bridge, err := newMediaBridgeWithClient(imageTestClient())
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.close()
	s := newReaderState()
	s.names = append(s.names, "media-reflow.html")
	s.articles = append(s.articles, readerInput{ArticleURL: bridge.fixture.URL + "/article", Content: imageHTML + s.articles[2].Content})
	s.selectArticle(len(s.articles) - 1)
	var ctx *ui.Context
	tt := ui.NewTester(func(c *ui.Context) { ctx = c; s.view(c) }, 1200, 800)
	tt.Scroll(1000, 400, 0, 1800)
	visible := func() int {
		top := s.viewport.Bounds(ctx).Y
		for i, h := range s.blockHandles {
			r := h.Bounds(ctx)
			if r.H > 0 && r.Y+r.H > top {
				return i
			}
		}
		return -1
	}
	before := visible()
	if before < 2 {
		t.Fatal("not scrolled beyond image")
	}
	result := fetchProbeImage(context.Background(), imageTestClient(), bridge.fixture.URL+"/image.png", s.articleURL)
	if result.err != nil {
		t.Fatal(result.err)
	}
	var imageBlock *readerBlock
	walkReaderBlocks(s.blocks, func(b *readerBlock) {
		if b.Kind == "img" {
			imageBlock = b
		}
	})
	if imageBlock == nil {
		t.Fatal("image node missing")
	}
	s.imageMu.Lock()
	s.imageResults = append(s.imageResults, imageProbeCompletion{block: imageBlock, result: result})
	s.imageMu.Unlock()
	tt.Frame()
	if imageBlock.Image == nil {
		t.Fatal("image not applied")
	}
	if after := visible(); after != before {
		t.Fatalf("image completion moved paragraph %d to %d", before, after)
	}
}
