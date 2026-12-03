package main

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/clip-rss/clip/api"
	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestNativeDialogReviewImages(t *testing.T) {
	directory := os.Getenv("CLIP_NATIVE_REVIEW_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_NATIVE_REVIEW_IMAGES to render dialog review sheets")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	for _, screen := range []string{"settings", "settings-management", "subscription", "history", "failure", "category", "edit", "delete", "info", "feed-menu"} {
		for _, theme := range []string{"light", "dark"} {
			sheet := image.NewRGBA(image.Rect(0, 0, 2400, 600))
			for index, language := range []string{"zh", "zh-TW", "en"} {
				view := &runtimeView{
					state: clipruntime.UIState{SidebarWidth: 260, ListWidth: 380}, sidebar: 260, list: 380,
					settings: store.Settings{Language: language, Theme: theme, ReaderBackground: "default"},
				}
				switch screen {
				case "feed-menu":
					view.feeds = []store.Feed{{ID: 1, Title: "每日阅读 / Daily reading", Status: "paused"}}
				case "settings", "settings-management":
					view.interactions.settingsOpen = true
					view.interactions.managementOpen = screen == "settings-management"
				case "subscription":
					view.interactions.addOpen = true
					view.interactions.feedURL = "https://example.com/feed"
					view.interactions.preview = &api.FeedPreview{Title: "Example feed", URL: view.interactions.feedURL}
					view.interactions.feedTitle = "Example feed"
				case "history":
					view.state.SearchHistory = []string{"RSS", "Design"}
				case "category":
					view.treeEdit = treeEditor{open: true, kind: "new", name: "阅读 / Reading"}
				case "edit":
					view.treeEdit = treeEditor{open: true, kind: "editFeed", name: "每日阅读 / Daily reading", url: "https://example.com/feed", interval: 60, maxItems: 100}
				case "delete":
					view.treeEdit = treeEditor{open: true, kind: "deleteCategory", name: "阅读 / Reading"}
				case "info":
					view.feeds = []store.Feed{{ID: 1, Title: "每日阅读 / Daily reading", URL: "https://example.test/feed.xml", Description: "用于核对原生弹窗的合成订阅 / Synthetic review subscription", Status: "active"}}
					view.treeEdit = treeEditor{open: true, kind: "info", id: 1}
				case "failure":
					view.listError = i18n.BackendMessages(language)["feed.urlEmpty"]
					view.status = view.listError
				}
				tt := ui.NewTester(func(c *ui.Context) {
					colors := shellTheme(theme, false)
					c.SetTheme(&colors)
					if screen == "feed-menu" {
						c.SetMenuPresentation(ui.PopoverMenus)
					}
					view.shell(c, func() {})
				}, 800, 600)
				if screen == "settings-management" {
					tt.Scroll(400, 300, 0, 100000)
				}
				if screen == "history" {
					if err := tt.Click(view.text("native.search")); err != nil {
						t.Fatal(err)
					}
					tt.Advance(150 * time.Millisecond)
				}
				if screen == "feed-menu" {
					if err := tt.RightClick(view.feeds[0].Title); err != nil {
						t.Fatal(err)
					}
					tt.Advance(150 * time.Millisecond)
				}
				draw.Draw(sheet, image.Rect(index*800, 0, (index+1)*800, 600), tt.Image(), image.Point{}, draw.Src)
			}
			file, err := os.Create(filepath.Join(directory, screen+"-"+theme+"-languages.png"))
			if err != nil {
				t.Fatal(err)
			}
			encodeErr := png.Encode(file, sheet)
			closeErr := file.Close()
			if encodeErr != nil || closeErr != nil {
				t.Fatalf("review sheet: %v %v", encodeErr, closeErr)
			}
		}
	}
}

func TestNativeFeedStatusReviewImages(t *testing.T) {
	directory := os.Getenv("CLIP_NATIVE_REVIEW_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_NATIVE_REVIEW_IMAGES for feed status sheets")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"light", "dark"} {
		sheet := image.NewRGBA(image.Rect(0, 0, 780, 160))
		for index, language := range []string{"zh", "zh-TW", "en"} {
			failure := "连接失败 / Connection failed: remote server unavailable"
			feeds := []store.Feed{
				{ID: 1, Title: "正在刷新 / Refreshing"},
				{ID: 2, Title: "暂停订阅 / Paused", Status: "paused"},
				{ID: 3, Title: "很长的错误订阅名称 / A long failed subscription", Status: "error", LastError: &failure},
			}
			v := &runtimeView{settings: store.Settings{Language: language}, feedID: 2, unread: map[int64]int{1: 12, 2: 123456, 3: 99}, refreshingFeeds: map[int64]bool{1: true}}
			tt := ui.NewTester(func(c *ui.Context) {
				colors := shellTheme(theme, false)
				c.SetTheme(&colors)
				ui.Column(c).Fill().Background(colors.Background).Gap(4).Padding(8).Children(func() {
					for _, feed := range feeds {
						v.feedRow(c, feed, 0)
					}
				})
			}, 260, 160)
			draw.Draw(sheet, image.Rect(index*260, 0, (index+1)*260, 160), tt.Image(), image.Point{}, draw.Src)
		}
		file, err := os.Create(filepath.Join(directory, "feed-status-"+theme+"-languages.png"))
		if err != nil {
			t.Fatal(err)
		}
		encodeErr := png.Encode(file, sheet)
		closeErr := file.Close()
		if encodeErr != nil || closeErr != nil {
			t.Fatalf("feed review sheet: %v %v", encodeErr, closeErr)
		}
	}
}

// Opt-in review artifacts use the actual shell renderer with synthetic data.
// They are visual inspection aids, not substitutes for native OS validation.
func TestNativeShellReviewImages(t *testing.T) {
	directory := os.Getenv("CLIP_NATIVE_REVIEW_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_NATIVE_REVIEW_IMAGES to render synthetic shell review images")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"light", "dark"} {
		view := &runtimeView{
			state: clipruntime.UIState{SidebarWidth: 260, ListWidth: 380}, sidebar: 260, list: 380,
			settings: store.Settings{Language: "zh", Theme: theme, ReaderBackground: "default", LiquidGlass: true},
			feeds:    []store.Feed{{ID: 1, Title: "科技与设计"}, {ID: 2, Title: "每日阅读"}},
			items:    []store.Item{{ID: 1, Title: "为阅读留一点空间"}, {ID: 2, Title: "今天值得关注的故事"}},
			selected: &store.Item{ID: 1, Title: "为阅读留一点空间", Summary: "好的阅读体验，让注意力回到内容本身。\n\n这是用于核对原生外壳布局的合成文章。三栏、工具栏和阅读区使用正式入口的组件与主题。"},
		}
		for _, width := range []int{800, 1200} {
			tt := ui.NewTester(func(c *ui.Context) {
				colors := shellTheme(theme, false)
				c.SetTheme(&colors)
				view.shell(c, func() {})
			}, width, 800)
			name := theme + "-wide.png"
			if width == 800 {
				name = theme + "-minimum.png"
			}
			file, err := os.Create(filepath.Join(directory, name))
			if err != nil {
				t.Fatal(err)
			}
			encodeErr := png.Encode(file, tt.Image())
			closeErr := file.Close()
			if encodeErr != nil || closeErr != nil {
				t.Fatalf("review image: %v %v", encodeErr, closeErr)
			}
		}
	}
}
