package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font/gofont/goregular"
)

func TestRegisterReaderFonts(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "regular.ttf"), goregular.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	families, err := registerReaderFonts(dir)
	if err != nil || len(families) != 1 {
		t.Fatalf("%v: %v", families, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.otf"), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := registerReaderFonts(dir); err == nil {
		t.Fatal("invalid font silently accepted")
	}
}

func TestTypographyReflowKeepsVisibleBlock(t *testing.T) {
	s := newReaderState()
	s.selectArticle(2)
	var context *ui.Context
	tt := ui.NewTester(func(c *ui.Context) { context = c; s.view(c) }, 1200, 800)
	tt.Scroll(1000, 400, 0, 1800)
	visible := func() int {
		top := s.viewport.Bounds(context).Y
		for i, h := range s.blockHandles {
			r := h.Bounds(context)
			if r.H > 0 && r.Y+r.H > top {
				return i
			}
		}
		return -1
	}
	for _, change := range []func(){func() { s.fontSize = 25 }, func() { s.lineHeight = 2 }, func() { s.contentWidth = 460 }, func() { s.fontFamily = "SimSun" }} {
		before := visible()
		if before < 1 {
			t.Fatal("test did not scroll into the article")
		}
		s.preserveTypographyPosition(context)
		change()
		tt.Frame()
		if after := visible(); after != before {
			t.Fatalf("reflow moved from block %d to %d", before, after)
		}
	}
}
