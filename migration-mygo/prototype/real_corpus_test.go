package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// Explicit opt-in: snapshots remain in ignored output, never fetch during tests.
func TestRealArticleTextRetention(t *testing.T) {
	pattern := os.Getenv("CLIP_REAL_ARTICLES")
	if pattern == "" {
		t.Skip("set CLIP_REAL_ARTICLES to an explicit snapshot glob")
	}
	files, err := filepath.Glob(pattern)
	if err != nil || len(files) == 0 {
		t.Fatalf("snapshot glob: %v (%d files)", err, len(files))
	}
	normalize := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			in, err := loadReaderInput(path)
			if err != nil {
				t.Fatal(err)
			}
			blocks := parseReader(in.Content, in.baseURL())
			var rendered strings.Builder
			for _, b := range blocks {
				rendered.WriteString(b.Text)
				rendered.WriteByte(' ')
			}
			got := normalize(rendered.String())
			doc, err := html.Parse(strings.NewReader(in.Content))
			if err != nil {
				t.Fatal(err)
			}
			checked := 0
			cursor := 0
			var walk func(*html.Node)
			walk = func(n *html.Node) {
				if ignored(n) {
					return
				}
				if n.Type == html.TextNode {
					text := normalize(n.Data)
					if len(text) >= 40 {
						checked++
						index := strings.Index(got[cursor:], text)
						if index < 0 {
							t.Errorf("visible text lost or reordered: %.100s", text)
						} else {
							cursor += index + len(text)
						}
					}
				}
				for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
					walk(ch)
				}
			}
			walk(doc)
			if checked == 0 || len(blocks) == 0 || htmlMarkdown(in.Content, in.baseURL()) == "" {
				t.Fatal("empty corpus or candidate")
			}
			t.Logf("blocks=%d visible text chunks checked=%d", len(blocks), checked)
		})
	}
}
