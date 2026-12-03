package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func TestIndependentMarkdownStructure(t *testing.T) {
	source := `<h2>Title</h2><p>Hello <strong>bold</strong> and <em>italic</em> <a href="../guide">guide</a>.</p><blockquote><p>Quote</p></blockquote><ol start="3"><li>Outer<ul><li>Inner</li></ul></li><li>Next</li></ol><table><tr><th>A</th><th>B</th></tr><tr><td>C</td><td>D</td></tr></table>`
	md := htmlMarkdown(source)
	for _, want := range []string{"## Title", "Hello **bold** and *italic*", "[guide](<https://example.com/guide>)", "> Quote", "3. Outer", "- Inner", "4. Next", "| A | B |", "| C | D |"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in %s", want, md)
		}
	}
	tt := ui.NewTester(func(c *ui.Context) { markdown.View(c, md, nil) }, 800, 1200)
	for _, want := range []string{"Title", "Hello bold and italic guide.", "Quote", "Outer", "Inner", "Next", "A", "B", "C", "D"} {
		if !tt.HasText(want) {
			t.Errorf("renderer missing %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("guide"); err != nil {
		t.Fatal(err)
	}
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != "https://example.com/guide" {
		t.Fatal(urls)
	}
}

func TestMarkdownCodeMediaAndProtocol(t *testing.T) {
	md := htmlMarkdown("<p>Before<img alt='ALT' src='../a.png'>After</p><pre>  code\n```\n</pre><p><a href='javascript:alert(1)'>Visible</a></p><script>SECRET</script>")
	for _, want := range []string{"Before", "ALT", "https://example.com/a.png", "After", "````", "  code\n```", "Visible"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q: %s", want, md)
		}
	}
	if strings.Contains(md, "SECRET") || strings.Contains(md, "javascript:") {
		t.Fatal(md)
	}
	if !(strings.Index(md, "Before") < strings.Index(md, "ALT") && strings.Index(md, "ALT") < strings.Index(md, "After")) {
		t.Fatal("media reordered")
	}
}

func BenchmarkHTMLDocumentCandidate(b *testing.B) {
	source, err := readerSamples.ReadFile("samples/03-long.html")
	if err != nil {
		b.Fatal(err)
	}
	text := string(source)
	for b.Loop() {
		parseReader(text)
	}
}

func BenchmarkHTMLMarkdownCandidate(b *testing.B) {
	source, err := readerSamples.ReadFile("samples/03-long.html")
	if err != nil {
		b.Fatal(err)
	}
	text := string(source)
	for b.Loop() {
		htmlMarkdown(text)
	}
}
