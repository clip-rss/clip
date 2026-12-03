package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestReaderCrossParagraphDragCopiesOnlySelectedText(t *testing.T) {
	s := newReaderState()
	s.names = append(s.names, "drag-selection.html")
	s.articles = append(s.articles, readerInput{Content: `<h1>Excluded heading</h1><p>First paragraph alpha</p><p>Second paragraph beta</p><p>Excluded tail</p>`, ArticleURL: sampleBaseURL})
	s.selectArticle(len(s.articles) - 1)
	tt := ui.NewTester(s.view, 1200, 800)
	first, ok := tt.Find("First paragraph alpha")
	if !ok {
		t.Fatal("first paragraph absent")
	}
	second, ok := tt.Find("Second paragraph beta")
	if !ok {
		t.Fatal("second paragraph absent")
	}
	tt.Press(first.X+1, first.Y+8)
	tt.Move(second.X+240, second.Y+8)
	tt.Release(second.X+240, second.Y+8)
	tt.Key(ui.Cmd, ui.KeyC)
	copied := tt.Clipboard()
	if !strings.Contains(copied, "First paragraph alpha") || !strings.Contains(copied, "Second paragraph beta") || strings.Contains(copied, "Excluded") {
		t.Fatalf("cross-paragraph drag copied %q", copied)
	}
}
