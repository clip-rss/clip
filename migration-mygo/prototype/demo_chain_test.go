package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestReaderCompleteDemoChain(t *testing.T) {
	bridge, err := newMediaBridgeWithClient(imageTestClient())
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.close()
	s := newReaderState()
	defer s.cancelImages()
	s.names = append(s.names, "demo-chain.html")
	s.articles = append(s.articles, readerInput{ArticleURL: bridge.fixture.URL + "/article", Content: `<h1>完整演示链</h1><img src="/animated.gif">` + s.articles[2].Content})
	tt := ui.NewTester(s.view, 1200, 800)
	if err := tt.Click("demo-chain.html"); err != nil {
		t.Fatal(err)
	}
	if s.selected != len(s.articles)-1 || !tt.HasText("完整演示链") {
		t.Fatal("article selection failed")
	}
	tt.Scroll(1000, 400, 0, 600)
	if s.readerScroll.Y <= 0 {
		t.Fatal("long article did not scroll")
	}
	tt.Scroll(1000, 400, 0, -100000)
	if err := tt.Click("完整演示链"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	copied := tt.Clipboard()
	if !strings.Contains(copied, "第 1 段") || !strings.Contains(copied, "第 200 段") {
		t.Fatalf("copy did not retain full long article: %q", copied)
	}
	tt.Scroll(1000, 400, 0, -100000)
	if err := tt.Click("Load image / GIF"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for s.blocks[1].GIFPlayer == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	if _, ok := tt.Find("GIF 动画"); !ok {
		t.Fatal("media did not open")
	}
	var player *ui.VideoPlayer
	walkReaderBlocks(s.blocks, func(b *readerBlock) {
		if b.GIFPlayer != nil {
			player = b.GIFPlayer
		}
	})
	if player == nil {
		t.Fatal("GIF player absent")
	}
	if err := tt.Click("01-structure.html"); err != nil {
		t.Fatal(err)
	}
	if s.selected != 0 || tt.HasText("停止 GIF") || !tt.HasText("中文 English · 繁體閱讀 👋") {
		t.Fatal("return to article list failed")
	}
	if len(s.imagePending) != 0 || len(s.imageResults) != 0 {
		t.Fatal("media work survived return")
	}
}
