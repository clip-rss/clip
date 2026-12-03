package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestReaderUsesActualBodyAndFullTextToggle(t *testing.T) {
	v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Title: "Reading title", Content: "<p>RSS body</p>", FullContent: "<h2>Full heading</h2><p>Extracted body</p>", Summary: "List summary must not replace body"}}
	v.settings.Language = "en"
	tt := ui.NewTester(v.readerPane, 800, 600)
	if !tt.HasText("Extracted body") || tt.HasText("RSS body") || tt.HasText(v.selected.Summary) {
		t.Fatalf("wrong body: %v", tt.Texts())
	}
	if _, ok := tt.Find(v.text("note.placeholder")); ok {
		t.Fatal("note editor is permanently visible")
	}
	if err := tt.Click(v.text("reader.fullText.showSummary")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("RSS body") || tt.HasText("Extracted body") || !tt.HasText(v.text("reader.fullText.summaryOnly")) {
		t.Fatal("RSS toggle/end hint inconsistent")
	}
	if err := tt.Click(v.text("reader.fullText.showFull")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Extracted body") {
		t.Fatal("full text did not return")
	}
	if err := tt.Click(v.text("note.title")); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find(v.text("note.placeholder")); !ok {
		t.Fatal("note drawer did not open")
	}
	if err := tt.Click(v.text("reader.toolbar.closeNote")); err != nil {
		t.Fatal(err)
	}
	if v.noteOpen {
		t.Fatal("note drawer did not close")
	}
	if v.selected.Content != "<p>RSS body</p>" || v.selected.FullContent != "<h2>Full heading</h2><p>Extracted body</p>" {
		t.Fatal("view toggle mutated stored sources")
	}
	v.selected.Content, v.selected.FullContent = "", ""
	tt.Frame()
	if !tt.HasText(v.text("reader.noContent")) || tt.HasText(v.selected.Summary) {
		t.Fatal("list summary replaced absent article content")
	}
}

func TestReaderInlineLinksAndCrossParagraphSelection(t *testing.T) {
	v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Title: "Excluded heading", URL: "https://example.test/news/article", Content: `<p>First paragraph alpha</p><p>Second paragraph beta</p><p><a href="../guide">External guide</a> <a href="javascript:alert(1)">blocked</a></p><p>Excluded tail</p>`}}
	tt := ui.NewTester(v.readerPane, 800, 600)
	if err := tt.Click("External guide"); err != nil {
		t.Fatal(err)
	}
	if opened := tt.OpenedURLs(); len(opened) != 1 || opened[0] != "https://example.test/guide" {
		t.Fatalf("opened=%v", opened)
	}
	first, _ := tt.Find("First paragraph alpha")
	second, _ := tt.Find("Second paragraph beta")
	tt.Press(first.X+1, first.Y+8)
	tt.Move(second.X+240, second.Y+8)
	tt.Release(second.X+240, second.Y+8)
	tt.Key(ui.Cmd, ui.KeyC)
	if copied := tt.Clipboard(); !strings.Contains(copied, "First paragraph alpha") || !strings.Contains(copied, "Second paragraph beta") || strings.Contains(copied, "Excluded") {
		t.Fatalf("copied=%q", copied)
	}
}

func TestReaderAnchorJumpReturnAndNestedTable(t *testing.T) {
	source := `<p><a href="#deep">Jump inside table</a></p>` + strings.Repeat("<p>Earlier paragraph</p>", 30) + `<table><tr><td><p>Cell intro</p><p id="deep">Deep cell target</p><table><tr><td>Nested cell</td></tr></table></td><td>Neighbor</td></tr></table>` + strings.Repeat("<p>Later paragraph</p>", 20)
	v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Title: "Anchor article", URL: "https://example.test/article", Content: source}}
	v.settings.Language = "en"
	tt := ui.NewTester(v.readerPane, 800, 600)
	if !tt.HasText("Deep cell target") || !tt.HasText("Nested cell") {
		t.Fatal("nested table lost content")
	}
	link, ok := tt.AccessByRole(ui.RoleLink, "Jump inside table")
	if !ok {
		t.Fatal("anchor link missing")
	}
	tt.ClickAt(link.Bounds.X+link.Bounds.W/2, link.Bounds.Y+link.Bounds.H/2)
	tt.Frame()
	if len(tt.OpenedURLs()) != 0 || v.readerScroll.Y < 600 || len(v.reader.returns) != 1 {
		t.Fatalf("jump=%+v returns=%v urls=%v", v.readerScroll, v.reader.returns, tt.OpenedURLs())
	}
	if target, ok := tt.Find("Deep cell target"); !ok || target.Y < readerToolbarHeight-0.5 || target.Y >= 600 {
		t.Fatalf("anchor target hidden by the fixed toolbar: %+v", target)
	}
	if err := tt.Click(v.text("reader.toolbar.backToPosition")); err != nil {
		t.Fatal(err)
	}
	if v.readerScroll.Y != 0 || len(v.reader.returns) != 0 {
		t.Fatal("anchor return failed")
	}
}

func TestReaderReviewScreenshots(t *testing.T) {
	dir := os.Getenv("CLIP_NATIVE_READER_IMAGES")
	if dir == "" {
		t.Skip("set CLIP_NATIVE_READER_IMAGES for reader review images")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"light", "dark"} {
		for _, width := range []int{360, 560, 900} {
			v := &runtimeView{settings: store.DefaultSettings(), feeds: []store.Feed{{ID: 1, Title: "Clip · 设计与技术"}}, selected: &store.Item{ID: 1, FeedID: 1, Title: "让阅读回归内容 / A native reading experience", Author: "Clip", URL: "https://example.test/article", PublishedAt: time.Now().Add(-time.Hour), Categories: `["设计","Native UI"]`, Content: `<p>正文使用独立文档模型，保留内容结构与中文排版。The reader renders the article itself.</p><h2>结构与层级</h2><p>支持 <strong>粗体</strong>、<em>斜体</em>、<code>inline code</code> 与 <a href="../guide">外部链接</a>。</p><blockquote><p>阅读界面采用统一主题和清晰的排版。</p></blockquote><ol start="3"><li>保留列表编号</li><li>让操作按需出现</li></ol><pre>func read() {
  return article
}</pre><table><tr><th>组件</th><th>状态</th></tr><tr><td>正文</td><td>原生文档</td></tr></table>`}}
			v.settings.Theme, v.settings.Language = theme, "zh"
			tt := ui.NewTester(func(c *ui.Context) { th := shellTheme(theme, false); c.SetTheme(&th); v.readerPane(c) }, width, 800)
			tt.Frame()
			file, err := os.Create(filepath.Join(dir, fmt.Sprintf("reader-%s-%d.png", theme, width)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(file, tt.Image())
			closeErr := file.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("screenshot=%v close=%v", err, closeErr)
			}
		}
	}
}

func TestReaderSelectedActionIconsStayVisible(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			v := &runtimeView{settings: store.DefaultSettings(), noteOpen: true, selected: &store.Item{ID: 1, Content: "<p>RSS</p>", FullContent: "<p>Full</p>"}}
			v.settings.Theme = theme
			tt := ui.NewTester(func(c *ui.Context) { th := shellTheme(theme, false); c.SetTheme(&th); v.readerPane(c) }, 800, 600)
			for _, label := range []string{v.text("note.title"), v.text("reader.fullText.showSummary")} {
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("missing action: %s", label)
				}
				low, high := [3]uint32{65535, 65535, 65535}, [3]uint32{}
				img := tt.Image()
				for y := int(r.Y) + 6; y < int(r.Y+r.H)-6; y++ {
					for x := int(r.X) + 6; x < int(r.X+r.W)-6; x++ {
						red, green, blue, _ := img.At(x, y).RGBA()
						for i, value := range []uint32{red, green, blue} {
							low[i], high[i] = min(low[i], value), max(high[i], value)
						}
					}
				}
				if max(high[0]-low[0], high[1]-low[1], high[2]-low[2]) < 40*257 {
					t.Fatalf("selected icon blends into its background: %s", label)
				}
			}
		})
	}
}

func TestReaderToolbarFitsNarrowPaneAndSettingsReturnFocus(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, width := range []int{160, 360, 560} {
			v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Title: strings.Repeat("Long title 中文", 10), Content: "<p>Body</p>"}}
			v.settings.Language = language
			// With a return location the full toolbar has eight actions;
			// every action must remain reachable in the horizontal row.
			v.prepareReader()
			v.reader.returns = []float32{0}
			tt := ui.NewTester(v.readerPane, width, 600)
			tt.Frame()
			keys := []string{"reader.toolbar.star", "reader.settings.title"}
			if width >= 450 {
				keys = append(keys, "reader.toolbar.backToPosition", "reader.toolbar.markRead", "note.title", "reader.toolbar.openInBrowser", "reader.fullText.fetch", "toolbar.focusMode")
			}
			for _, key := range keys {
				r, ok := tt.Find(v.text(key))
				if !ok || r.X < 0 || r.X+r.W > float32(width)+0.5 {
					t.Fatalf("%s width=%d %s=%+v found=%t", language, width, key, r, ok)
				}
			}
			if err := tt.Click(v.text("reader.settings.title")); err != nil {
				t.Fatal(err)
			}
			if !v.typographyOpen || !tt.HasText(v.text("reader.settings.fontSize")) {
				t.Fatal("reading settings did not open")
			}
			tt.Key(0, ui.KeyEscape)
			if v.typographyOpen || !tt.Focused(v.text("reader.settings.title")) {
				t.Fatal("Escape did not close reading settings and return focus")
			}
		}
	}
}
