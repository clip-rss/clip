package reading

import (
	"strings"
	"testing"
)

func TestBodyAndFullTextStates(t *testing.T) {
	for _, tc := range []struct {
		name, content, full string
		loading, summary    bool
		body, mode          string
	}{
		{"rss", "<p>RSS</p>", "", false, false, "<p>RSS</p>", "fetch"},
		{"loading", "RSS", "", true, false, "RSS", "fetching"},
		{"extracted", "RSS", "FULL", false, false, "FULL", "full"},
		{"summary", "RSS", "FULL", false, true, "RSS", "summary"},
		{"full only", "  ", "FULL", false, false, "FULL", "done"},
		{"empty full", "RSS", "  ", false, false, "RSS", "fetch"},
		{"empty", "", "", false, false, "", "fetch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Body(tc.content, tc.full, tc.summary); got != tc.body {
				t.Fatalf("body=%q", got)
			}
			if got := FullTextMode(tc.content, tc.full, tc.loading, tc.summary); got != tc.mode {
				t.Fatalf("mode=%q", got)
			}
		})
	}
}

func TestHTMLDoesNotOverrideArticleBaseOrExecuteContent(t *testing.T) {
	blocks := Parse(`<base href="https://other.test/"><script>secret</script><style>hidden</style><template>template</template><p id="中文">前 <a href="../guide">guide</a><s>old</s><code>x &lt; y</code><hr><p>后`, "https://example.test/news/item?q=1#old")
	var text string
	var target string
	strike, code, rule := false, false, false
	for _, b := range blocks {
		text += b.Text
		if b.Kind == "hr" {
			rule = true
		}
		for _, link := range b.Links {
			target = link
		}
		for _, span := range b.Spans {
			strike = strike || span.Strikethrough
			code = code || span.Code
		}
	}
	if strings.Contains(text, "secret") || strings.Contains(text, "hidden") || strings.Contains(text, "template") || !strings.Contains(text, "前 guideoldx < y后") {
		t.Fatalf("text=%q", text)
	}
	if target != "https://example.test/guide" || !strike || !code || !rule {
		t.Fatalf("target=%q strike=%t code=%t rule=%t", target, strike, code, rule)
	}
	if len(blocks[0].Anchors) != 1 || blocks[0].Anchors[0] != "中文" {
		t.Fatalf("anchor=%v", blocks[0].Anchors)
	}
}

func TestLinksWithoutBaseAndLocalArticleIdentity(t *testing.T) {
	if ResolveURL("../guide", "", false) != "" || ResolveURL("#toc", "", false) != "" {
		t.Fatal("invented an article base")
	}
	if got := ResolveURL("https://example.test/guide", "", false); got != "https://example.test/guide" {
		t.Fatalf("absolute=%q", got)
	}
	if anchor, local := LocalAnchor("https://example.test/a?q=1#中文", "https://example.test/a?q=1"); !local || anchor != "中文" {
		t.Fatalf("anchor=%q local=%t", anchor, local)
	}
	if _, local := LocalAnchor("https://example.test/a?q=2#toc", "https://example.test/a?q=1"); local {
		t.Fatal("another article query became a local jump")
	}
}

func TestNestedTableBlocksAndRowGroups(t *testing.T) {
	blocks := Parse(`<table><tbody><tr><td rowspan="0"><p>Intro</p><ul><li>item</li></ul><table><tr><td>Inner</td></tr></table></td><td>A</td></tr><tr><td>B</td></tr></tbody><tbody><tr><td>C</td><td>D</td></tr></tbody></table>`)
	cells, columns := LayoutTable(blocks, blocks[0].Table)
	if columns != 2 || len(cells) != 5 || cells[0].Rows != 2 || cells[3].Column != 1 {
		t.Fatalf("columns=%d cells=%+v", columns, cells)
	}
	inner := cells[0].Block.Blocks
	if len(inner) != 3 || inner[0].Text != "Intro" || inner[1].Prefix != "• " || inner[2].Cells[0].Text != "Inner" {
		t.Fatalf("nested=%+v", inner)
	}
}
