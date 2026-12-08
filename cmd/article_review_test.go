package main

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestArticleQuickActionReviewImages(t *testing.T) {
	directory := os.Getenv("CLIP_NATIVE_REVIEW_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_NATIVE_REVIEW_IMAGES for article review sheets")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"light", "dark"} {
		for _, selected := range []bool{false, true} {
			sheet := image.NewRGBA(image.Rect(0, 0, 1020, 480))
			for index, language := range []string{"zh", "zh-TW", "en"} {
				v := &runtimeView{
					settings: store.Settings{Language: language, Theme: theme},
					feeds:    []store.Feed{{ID: 1, Title: "设计与科技 · Design and technology"}},
					items: []store.Item{
						{ID: 1, FeedID: 1, Title: "为阅读留一点空间 / Space for reading", Summary: "长标题与两行摘要不应被悬停操作挤压。Quick actions overlay the title without changing its layout.", URL: "https://example.test/1", PublishedAt: time.Now().Add(-2 * time.Hour)},
						{ID: 2, FeedID: 1, Title: "已读、星标与笔记 / Saved story", IsRead: true, IsStarred: true, Note: "A note", Summary: "已星标常态可见，笔记保留独立状态图标。", PublishedAt: time.Now().Add(-48 * time.Hour)},
					},
				}
				if selected {
					v.selected = &v.items[0]
				}
				tt := ui.NewTester(func(c *ui.Context) {
					colors := shellTheme(theme, false)
					c.SetTheme(&colors)
					v.articleList(c)
				}, 340, 480)
				row, ok := tt.AccessByRole(ui.RoleButton, v.items[0].Title)
				if !ok {
					t.Fatal("review article missing")
				}
				tt.Move(row.Bounds.X+20, row.Bounds.Y+45)
				tt.Advance(150 * time.Millisecond)
				draw.Draw(sheet, image.Rect(index*340, 0, (index+1)*340, 480), tt.Image(), image.Point{}, draw.Src)
			}
			prefix := "article-hover-"
			if selected {
				prefix = "article-selected-hover-"
			}
			file, err := os.Create(filepath.Join(directory, prefix+theme+"-languages.png"))
			if err != nil {
				t.Fatal(err)
			}
			encodeErr := png.Encode(file, sheet)
			closeErr := file.Close()
			if encodeErr != nil || closeErr != nil {
				t.Fatalf("article review image: %v %v", encodeErr, closeErr)
			}
		}
	}
}
