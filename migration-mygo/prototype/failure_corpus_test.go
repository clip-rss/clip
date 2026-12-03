package main

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
)

func TestFailureCorpusKeepsTableListTextAndLink(t *testing.T) {
	source, err := readerSamples.ReadFile("samples/08-failure-boundaries.html")
	if err != nil {
		t.Fatal(err)
	}
	blocks := parseReader(string(source))
	var text strings.Builder
	var cell readerBlock
	for _, b := range blocks {
		text.WriteString(b.Text)
		if len(b.Cells) > 0 {
			cell = b.Cells[0]
		}
	}
	for _, want := range []string{"单元格第一段", "列表中的普通文字不可丢失", "列表内链接", "单元格最后一段", "嵌入替代文字", "后续正文仍保留"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(text.String(), "DO_NOT_RENDER_SCRIPT") {
		t.Fatal("script text rendered")
	}
	if !strings.Contains(cell.Text, "\n") {
		t.Fatal("cell block boundaries lost")
	}
	tt := ui.NewTester(func(c *ui.Context) { renderReaderSpans(c, cell).Width(500).Wrap() }, 600, 400)
	if err := tt.Click("列表内链接"); err != nil {
		t.Fatal(err)
	}
	urls := tt.OpenedURLs()
	if len(urls) != 1 || urls[0] != "https://example.com/guide" {
		t.Fatalf("wrong cell link target: %v", urls)
	}
}
