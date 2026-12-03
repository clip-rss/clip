package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestReaderProjectionRetainsTextAndSuppressesScripts(t *testing.T) {
	blocks := parseReader(`<p>之前<script>secret</script>之后<img src="a.png"></p><div>直属文字</div><video>视频替代文字</video>`)
	var all strings.Builder
	for _, b := range blocks {
		all.WriteString(b.Text)
	}
	for _, want := range []string{"之前之后", "直属文字", "视频替代文字", "[待验证媒体/嵌入: img]", "[待验证媒体/嵌入: video]"} {
		if !strings.Contains(all.String(), want) {
			t.Errorf("missing %q in %q", want, all.String())
		}
	}
	if strings.Contains(all.String(), "secret") {
		t.Fatal("script leaked into document")
	}
}

func TestReaderSwitchCandidatesAndArticle(t *testing.T) {
	s := newReaderState()
	tt := ui.NewTester(s.view, 1200, 800)
	if !tt.HasText("中文 English · 繁體閱讀 👋") {
		t.Fatal(tt.Texts())
	}
	for _, label := range []string{"Markdown 候选", "Markdown 源码", "HTML 源码", "文档节点", "02-malformed.html"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if !tt.HasText("异常 HTML") {
		t.Fatal(tt.Texts())
	}
	if s.selected != 1 || s.mode != 0 {
		t.Fatalf("unexpected state: %d/%d", s.selected, s.mode)
	}
}

func TestLongSampleKeepsAllParagraphs(t *testing.T) {
	s := newReaderState()
	s.selectArticle(2)
	count := 0
	for _, b := range s.blocks {
		if b.Kind == "p" {
			count++
		}
	}
	if count != 200 {
		t.Fatalf("got %d paragraphs", count)
	}
}

func TestLongArticleScrolls(t *testing.T) {
	for _, mode := range []int{0, 1, 2, 3} {
		s := newReaderState()
		s.selectArticle(2)
		s.mode = mode
		tt := ui.NewTester(s.view, 1200, 800)
		if s.readerScroll.MaxY <= 0 {
			t.Fatalf("mode %d: long article has no scroll range: %+v", mode, s.readerScroll)
		}
		tt.Scroll(1000, 400, 0, 300)
		if s.readerScroll.Y <= 0 {
			t.Fatalf("mode %d: wheel did not move article: %+v", mode, s.readerScroll)
		}
	}
}
