package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestReaderURLBoundary(t *testing.T) {
	for _, tc := range []struct {
		raw      string
		resource bool
		want     string
	}{
		{"../image.png", true, "https://example.com/image.png"},
		{"#part", false, "https://example.com/feed/article#part"},
		{"//cdn.example.org/a.gif", true, "https://cdn.example.org/a.gif"},
		{"javascript:alert(1)", false, ""},
		{"data:text/html,hello", true, ""},
		{"file:///C:/secret", false, ""},
		{"https://user:pass@example.com", false, ""},
		{"mailto:hello@example.com", false, "mailto:hello@example.com"},
		{"mailto:hello@example.com", true, ""},
	} {
		if got := resolveReaderURL(tc.raw, sampleBaseURL, tc.resource); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestNativeInlineLinkHitAndBlockedProtocol(t *testing.T) {
	blocks := parseReader(`<p>Read <a href="../guide"><strong>guide</strong></a> and <a href="javascript:alert(1)">blocked</a>.</p>`)
	tt := ui.NewTester(func(c *ui.Context) { renderReaderSpans(c, blocks[0]).Width(400) }, 500, 200)
	if err := tt.Click("guide"); err != nil {
		t.Fatal(err)
	}
	opened := tt.OpenedURLs()
	if len(opened) != 1 || opened[0] != "https://example.com/guide" {
		t.Fatalf("opened: %v", opened)
	}
	if !tt.HasText("Read guide and blocked.") {
		t.Fatalf("text: %v", tt.Texts())
	}
}

func TestDocumentStructureAndMediaOrder(t *testing.T) {
	blocks := parseReader(`<h2>Heading</h2><blockquote><p>Quote</p></blockquote><ol start="3"><li>Outer<ul><li>Inner</li></ul></li><li>Next</li></ol><p>Before<img src="../a.png" alt="alt">After</p><table><tr><th>A</th><th>B</th></tr><tr><td>C</td><td>D</td></tr></table>`)
	wants := []string{"Heading", "Quote", "Outer", "Inner", "Next", "Before", "[待验证媒体/嵌入: img] alt", "After", "A\tB\t", "C\tD\t"}
	if len(blocks) != len(wants) {
		t.Fatalf("blocks: %+v", blocks)
	}
	for i, want := range wants {
		if blocks[i].Text != want {
			t.Errorf("block %d = %q, want %q", i, blocks[i].Text, want)
		}
	}
	if blocks[0].Kind != "h2" || blocks[1].Prefix != "│ " || blocks[2].Prefix != "3. " || blocks[3].Depth != 2 || blocks[4].Prefix != "4. " {
		t.Fatalf("structure: %+v", blocks)
	}
	if len(blocks[8].Cells) != 2 || blocks[6].URL != "https://example.com/a.png" {
		t.Fatalf("table/media: %+v", blocks)
	}
}

func TestInlineStylesAndPreWhitespace(t *testing.T) {
	blocks := parseReader("<p>A<strong>B<em>C</em></strong><br>D</p><pre>  one\n    two\n</pre>")
	if len(blocks) != 2 {
		t.Fatalf("blocks: %+v", blocks)
	}
	if blocks[0].Text != "ABC\nD" || blocks[0].Spans[2].Weight != 700 || !blocks[0].Spans[2].Italic {
		t.Fatalf("inline: %+v", blocks[0])
	}
	if !strings.HasPrefix(blocks[1].Text, "  one\n    two") {
		t.Fatalf("whitespace lost: %q", blocks[1].Text)
	}
}

func TestTableSpans(t *testing.T) {
	blocks := parseReader(`<table><tr><th colspan="2">A</th></tr><tr><td rowspan="2">B</td><td>C</td></tr><tr><td>D</td></tr></table>`)
	if len(blocks) != 3 || len(blocks[0].Cells) != 1 || blocks[0].Cells[0].ColSpan != 2 {
		t.Fatalf("colspan: %+v", blocks)
	}
	if blocks[1].Cells[0].RowSpan != 2 {
		t.Fatalf("rowspan: %+v", blocks[1].Cells[0])
	}
	if htmlSpan("0") != 1 || htmlSpan("bad") != 1 || htmlSpan(" 3 ") != 3 {
		t.Fatal("invalid span normalization")
	}
}

func TestQuoteDepthAcrossParagraphs(t *testing.T) {
	blocks := parseReader(`<blockquote><p>First</p><p>Second</p><blockquote><p>Nested</p></blockquote><ul><li>Item</li></ul><p>Last</p></blockquote><p>Outside</p>`)
	if len(blocks) != 6 {
		t.Fatalf("blocks: %+v", blocks)
	}
	for i, want := range []int{1, 1, 2, 1, 1, 0} {
		if blocks[i].QuoteDepth != want {
			t.Errorf("block %d quote depth %d, want %d", i, blocks[i].QuoteDepth, want)
		}
	}
	if blocks[3].Prefix != "• " {
		t.Fatalf("list marker lost: %+v", blocks[3])
	}
}

func TestListNumberingAndParagraphs(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		prefixes     []string
	}{
		{"paragraphs", "<ol start='3'><li>\n<div>\n<p>First</p><p>Continuation</p></div></li><li>Next</li></ol>", []string{"3. ", "", "4. "}},
		{"reversed", "<ol reversed><li>First</li><li value='8'>Reset</li><li>Last</li></ol>", []string{"3. ", "8. ", "7. "}},
		{"reversed start", "<ol reversed start='0'><li>Zero</li><li>Negative</li></ol>", []string{"0. ", "-1. "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			blocks := parseReader(tc.source)
			if len(blocks) != len(tc.prefixes) {
				t.Fatalf("blocks: %+v", blocks)
			}
			for i, want := range tc.prefixes {
				if blocks[i].Prefix != want {
					t.Errorf("block %d prefix = %q, want %q", i, blocks[i].Prefix, want)
				}
			}
		})
	}
}
