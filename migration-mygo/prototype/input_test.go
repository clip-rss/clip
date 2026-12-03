package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestReaderInputSourceSelectionIsReadOnly(t *testing.T) {
	for _, tc := range []struct {
		name, full, want, kind string
		useFull                bool
	}{
		{"RSS", "<p>全文</p>", "<p>RSS</p>", "content", false},
		{"full", "<p>全文</p>", "<p>全文</p>", "full_content", true},
		{"missing full", "", "<p>RSS</p>", "content", true},
		{"blank full", " \n", "<p>RSS</p>", "content", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := readerInput{Content: "<p>RSS</p>", FullContent: tc.full, UseFullContent: tc.useFull}
			before := in
			text, kind := in.source()
			if text != tc.want || kind != tc.kind || in != before {
				t.Fatalf("source=%q kind=%q input=%+v", text, kind, in)
			}
		})
	}
}

func TestReaderInputUTF8BOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snapshot.json")
	data := append([]byte{0xef, 0xbb, 0xbf}, []byte(`{"article_url":"https://example.com/article","content":"<p>正文</p>"}`)...)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	in, err := loadReaderInput(path)
	if err != nil || in.Content != "<p>正文</p>" {
		t.Fatalf("input=%+v err=%v", in, err)
	}
}

func TestReaderInputUsesArticleBaseInBothCandidates(t *testing.T) {
	const base = "https://news.example.org/posts/123?view=all"
	source := `<base href="https://wrong.example/"><p><a href="../guide">指南</a><a href="#part">跳到正文</a><a href="javascript:alert(1)">禁用</a></p><h2 id="part">正文</h2><video><source src="data:bad"><source src="../movie.mp4"></video><object data="/embed">替代</object><script>SECRET</script>`
	blocks := parseReader(source, base)
	if blocks[0].Links[0] != "https://news.example.org/guide" {
		t.Fatalf("links=%v", blocks[0].Links)
	}
	anchor, local := readerLocalAnchor(blocks[0].Links[1], base)
	if anchor != "part" || !local {
		t.Fatal("custom article base broke local anchors")
	}
	if blocks[2].URL != "https://news.example.org/movie.mp4" || blocks[3].URL != "https://news.example.org/embed" {
		t.Fatalf("media: %+v", blocks)
	}
	md := htmlMarkdown(source, base)
	for _, target := range []string{"https://news.example.org/guide", "https://news.example.org/movie.mp4", "https://news.example.org/embed"} {
		if !strings.Contains(md, target) {
			t.Errorf("missing %s in %s", target, md)
		}
	}
	if strings.Contains(md, "wrong.example") || strings.Contains(md, "SECRET") || strings.Contains(md, "javascript:") {
		t.Fatal(md)
	}
}

func TestReaderInputInvalidBaseDoesNotInventRelativeTargets(t *testing.T) {
	for _, base := range []string{"", "file:///tmp/article", "https://user:pass@news.example/a", "/relative"} {
		in := readerInput{ArticleURL: base}
		if in.baseURL() != "" || validateReaderInput(in) == nil {
			t.Errorf("accepted base %q", base)
		}
		if got := resolveReaderURL(" ../image.png ", in.baseURL(), true); got != "" {
			t.Errorf("invented relative target %q", got)
		}
	}
	if got := resolveReaderURL("   ", sampleBaseURL, true); got != "" {
		t.Fatalf("blank resource resolved to article: %s", got)
	}
	if got := resolveReaderURL("https://cdn.example/a.png", "", true); got != "https://cdn.example/a.png" {
		t.Fatalf("lost independent absolute URL: %s", got)
	}
}

func TestReaderSourceToggleResetsNavigationAndKeepsOriginals(t *testing.T) {
	s := newReaderState()
	in := readerInput{Content: `<p>摘要</p>`, FullContent: `<p>全文内容</p>`, ArticleURL: "https://news.example/a#old"}
	s.articles[0] = in
	s.selectArticle(0)
	s.returnPositions = []float32{100}
	tt := ui.NewTester(s.view, 1200, 800)
	if err := tt.Click("切换 RSS / 全文"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("全文内容") || tt.HasText("摘要") || s.sourceKind != "full_content" || len(s.returnPositions) != 0 {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("切换 RSS / 全文"); err != nil {
		t.Fatal(err)
	}
	if s.articles[0] != in || !tt.HasText("摘要") || s.articleURL != "https://news.example/a" {
		t.Fatal("source toggle modified article data or base")
	}
}

func TestLoadReaderInputDoesNotModifyFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "article.json")
	for _, data := range []string{
		`{"content":"<p>摘要</p>","full_content":"<p>全文</p>","article_url":"https://news.example/a","use_full_content":true}`,
		`{"article_url":"file:///secret"}`, `{"content":`, `{} null`,
	} {
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		in, err := loadReaderInput(file)
		valid := strings.Contains(data, "https://news.example")
		if (err == nil) != valid {
			t.Fatalf("input=%s err=%v", data, err)
		}
		if valid && (!in.UseFullContent || in.FullContent != "<p>全文</p>") {
			t.Fatal(in)
		}
		got, err := os.ReadFile(file)
		if err != nil || string(got) != data {
			t.Fatal("snapshot was modified")
		}
	}
}
