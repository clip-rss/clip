package main

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLocalAnchorURL(t *testing.T) {
	for _, tc := range []struct {
		raw, anchor string
		local       bool
	}{
		{"#section", "section", true},
		{"#%E4%B8%AD%E6%96%87", "中文", true},
		{"#", "", true},
		{"https://example.com/feed/article#section", "section", true},
		{"../story#section", "section", false},
		{"https://other.example/#section", "section", false},
	} {
		anchor, local := readerLocalAnchor(resolveReaderURL(tc.raw, sampleBaseURL, false))
		if anchor != tc.anchor || local != tc.local {
			t.Errorf("%q: %q/%v", tc.raw, anchor, local)
		}
	}
}

func TestAnchorMapping(t *testing.T) {
	s := newReaderState()
	s.articles = append(s.articles, readerInput{ArticleURL: sampleBaseURL, Content: `<div id="container"><h2 id="heading">Title</h2><p>Text <span id="inline">inline</span><a name="legacy"></a></p><table><tr><td id="cell">Cell</td></tr></table><div id="empty"></div><p id="heading">Duplicate</p><script id="hidden">ignored</script></div>`})
	s.selectArticle(len(s.articles) - 1)
	for _, name := range []string{"container", "heading", "inline", "legacy", "cell", "empty"} {
		if _, ok := s.anchorBlocks[name]; !ok {
			t.Errorf("missing anchor %q", name)
		}
	}
	if s.anchorBlocks["heading"] != 0 {
		t.Fatal("duplicate id must keep the first target")
	}
	if _, ok := s.anchorBlocks["hidden"]; ok {
		t.Fatal("script became a navigation target")
	}
}

func TestExternalFragmentOpensBrowser(t *testing.T) {
	blocks := parseReader(`<p>Read <a href="../story#section">Other article</a>.</p>`)
	tt := ui.NewTester(func(c *ui.Context) {
		renderReaderSpans(c, blocks[0], func(string) { t.Fatal("external link treated as local") }).Width(400)
	}, 500, 200)
	if err := tt.Click("Other article"); err != nil {
		t.Fatal(err)
	}
	opened := tt.OpenedURLs()
	if len(opened) != 1 || opened[0] != "https://example.com/story#section" {
		t.Fatalf("opened: %v", opened)
	}
}

func TestAnchorClickReturnAndNoBrowser(t *testing.T) {
	s := newReaderState()
	s.selectArticle(3)
	tt := ui.NewTester(s.view, 1200, 800)
	if err := tt.Click("跳转到中部"); err != nil {
		t.Fatal(err)
	}
	if s.readerScroll.Y < 800 {
		t.Fatalf("anchor did not scroll: %+v", s.readerScroll)
	}
	if len(tt.OpenedURLs()) != 0 {
		t.Fatal("local anchor opened browser")
	}
	if len(s.returnPositions) != 1 {
		t.Fatal("no return position")
	}
	if err := tt.Click("返回跳转前位置"); err != nil {
		t.Fatal(err)
	}
	if s.readerScroll.Y != 0 || len(s.returnPositions) != 0 {
		t.Fatalf("return: %+v", s.readerScroll)
	}
	// A completed jump must not force the reader back on subsequent wheel input.
	s.navigateAnchor("middle")
	tt.Frame()
	before := s.readerScroll.Y
	tt.Scroll(1000, 400, 0, 150)
	if s.readerScroll.Y <= before {
		t.Fatal("jump kept pinning the scroll position")
	}
	// Selection still includes off-screen paragraphs after navigation.
	if err := tt.Click("返回跳转前位置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("锚点导航验证"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if copied := tt.Clipboard(); !strings.Contains(copied, "第 1 段") || !strings.Contains(copied, "第 80 段") {
		t.Fatalf("full document copy lost content: %q", copied)
	}
}

func TestAnchorHistoryMissingAndArticleReset(t *testing.T) {
	s := newReaderState()
	s.selectArticle(3)
	tt := ui.NewTester(s.view, 1200, 800)
	tt.Scroll(1000, 400, 0, 150)
	origin := s.readerScroll.Y
	s.navigateAnchor("middle")
	tt.Frame()
	middle := s.readerScroll.Y
	s.navigateAnchor("中文")
	tt.Frame()
	s.returnFromAnchor()
	tt.Frame()
	if math.Abs(float64(s.readerScroll.Y-middle)) > 1 {
		t.Fatal("nested return lost middle position")
	}
	s.returnFromAnchor()
	tt.Frame()
	if math.Abs(float64(s.readerScroll.Y-origin)) > 1 {
		t.Fatal("return lost original offset")
	}
	s.navigateAnchor("missing")
	tt.Frame()
	if s.navigationStatus == "" || len(s.returnPositions) != 0 || s.readerScroll.Y != origin {
		t.Fatal("missing target changed scroll/history or had no feedback")
	}
	s.navigateAnchor("middle")
	s.selectArticle(0)
	tt.Frame()
	if s.pendingAnchor != -1 || len(s.returnPositions) != 0 || s.readerScroll.Y != 0 {
		t.Fatal("article switch kept stale navigation")
	}
}
