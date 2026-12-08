package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clip-rss/clip/api"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

// Matches legacy-review/main.tsx. These are component comparisons, not OS captures.
func TestNativeComponentComparisonImages(t *testing.T) {
	directory := os.Getenv("CLIP_NATIVE_REVIEW_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_NATIVE_REVIEW_IMAGES for matched native component images")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	for _, screen := range []string{"shell", "shell-selected", "subscription", "subscription-detected", "subscription-duplicate", "subscription-error", "edit", "info", "delete", "inline-new", "category-selected", "category-warning", "category-full", "history", "search", "loading", "empty", "empty-unread", "empty-search", "summary", "filter-menu", "batch-menu", "sort-menu", "add-menu", "feed-menu", "feed-menu-danger"} {
		for _, theme := range []string{"light", "dark"} {
			for _, size := range [][2]int{{800, 600}, {1200, 800}, {1600, 900}} {
				v := &runtimeView{settings: store.Settings{Language: "zh", Theme: theme},
					state: clipruntime.UIState{SidebarWidth: 260, ListWidth: 380}, sidebar: 260, list: 380,
					feeds:  []store.Feed{{ID: 1, Title: "科技与设计", Status: "paused"}, {ID: 2, Title: "每日阅读", Status: "paused"}},
					unread: map[int64]int{1: 2}, totalUnread: 2,
					items: []store.Item{{ID: 1, FeedID: 1, Title: "为阅读留一点空间"}, {ID: 2, FeedID: 1, Title: "今天值得关注的故事"}},
				}
				if screen == "shell-selected" {
					v.selected = &store.Item{ID: 1, FeedID: 1, Title: "为阅读留一点空间", URL: "https://example.test/article", Content: "<p>选择一篇文章后，阅读栏显示文章操作、设置与搜索入口。</p>"}
				}
				v.interactions.addOpen = strings.HasPrefix(screen, "subscription")
				v.refreshOne = func(int64) {}
				if screen == "summary" {
					v.items[0].Summary = "<p>用<strong>原生界面</strong>阅读 &amp; 保存。  RSS\n摘要中的标签不应显示，实体与多余空白应正确处理。</p>"
					v.items[1].Summary = `<p><img src="https://review.invalid/image" alt="图片摘要" /></p>`
				}
				if strings.HasPrefix(screen, "empty") {
					v.items = nil
					if screen == "empty-unread" {
						v.interactions.filter = "unread"
					}
					if screen == "empty-search" {
						v.query = "阅读"
					}
				}
				if screen == "loading" {
					v.listLoading, v.items = true, nil
				}
				if screen == "search" {
					v.query, v.items = "阅读", v.items[:1]
				}
				if screen == "history" {
					v.state.SearchHistory = []string{"RSS", "Design", "中文笔记"}
				}
				if strings.HasPrefix(screen, "category-") {
					v.categories = []store.Category{{ID: 1, Name: "阅读分类"}}
					v.categoryID = 1
					v.feeds[0].CategoryID = &v.categoryID
				}
				if screen == "category-warning" || screen == "category-full" {
					count := 80
					if screen == "category-full" {
						count = 100
					}
					v.feeds[0].MaxItems = 100
					v.feeds[1].CategoryID = &v.categoryID
					v.unread = map[int64]int{1: count, 2: 1000}
					v.totalUnread = count + 1000
				}
				if screen == "inline-new" {
					v.editTree("new", 0, 0)
				}
				if screen == "delete" {
					v.treeEdit = treeEditor{open: true, kind: "deleteFeed", id: 1, name: "科技与设计"}
				}
				if screen == "edit" {
					v.treeEdit = treeEditor{open: true, kind: "editFeed", name: "Example feed", url: "https://example.com/feed", interval: 60, maxItems: 100}
				}
				if screen == "info" {
					v.treeEdit = treeEditor{open: true, kind: "info", id: 1}
					v.feeds[0].URL, v.feeds[0].Link, v.feeds[0].Description = "https://example.com/feed", "https://example.com", "Review subscription"
					v.feeds[0].UpdateInterval, v.feeds[0].MaxItems = 60, 100
				}
				if strings.HasPrefix(screen, "subscription-") {
					v.interactions.feedURL = "https://example.com/feed"
					if screen == "subscription-error" {
						v.interactions.feedError = "Review feed unavailable"
					} else {
						v.interactions.feedTitle = "Example feed"
						v.interactions.preview = &api.FeedPreview{URL: v.interactions.feedURL, Title: "Example feed", ItemCount: 12, AlreadyAdded: screen == "subscription-duplicate"}
					}
				}
				tt := ui.NewTester(func(c *ui.Context) {
					colors := shellTheme(theme, false)
					c.SetTheme(&colors)
					if strings.HasSuffix(screen, "-menu") || screen == "feed-menu-danger" {
						c.SetMenuPresentation(ui.PopoverMenus)
					}
					v.shell(c, func() {})
				}, size[0], size[1])
				if screen == "history" {
					if err := tt.Click(v.text("native.search")); err != nil {
						t.Fatal(err)
					}
					tt.Advance(150 * time.Millisecond)
				}
				var menuTrigger string
				switch screen {
				case "filter-menu":
					menuTrigger = v.text("article.filter.all")
				case "batch-menu":
					menuTrigger = v.text("native.articleActions")
				case "sort-menu":
					menuTrigger = v.text("sidebar.sort.title")
				case "add-menu":
					menuTrigger = v.text("sidebar.addMenu")
				case "feed-menu", "feed-menu-danger":
					if err := tt.RightClick(v.feeds[0].Title); err != nil {
						t.Fatal(err)
					}
				}
				if menuTrigger != "" {
					if err := tt.Click(menuTrigger); err != nil {
						t.Fatal(err)
					}
					tt.Key(0, ui.KeyDown)
				}
				if menuTrigger != "" || strings.HasPrefix(screen, "feed-menu") {
					tt.Advance(150 * time.Millisecond)
					if menuTrigger != "" {
						key := map[string]string{"filter-menu": "article.filter.all", "batch-menu": "article.actions.markAllRead", "sort-menu": "sidebar.sort.default", "add-menu": "sidebar.contextMenu.newFolder"}[screen]
						item, ok := tt.AccessByRole(ui.RoleMenuItem, v.text(key))
						if screen == "filter-menu" || screen == "sort-menu" {
							item, ok = tt.AccessByRole(ui.RoleMenuItemCheckBox, v.text(key))
						}
						if !ok {
							t.Fatal("review menu did not expose its first item")
						}
						tt.Move(item.Bounds.X+item.Bounds.W-8, item.Bounds.Y+16)
						tt.Advance(150 * time.Millisecond)
					}
					if strings.HasPrefix(screen, "feed-menu") {
						key := "rename"
						if screen == "feed-menu-danger" {
							key = "delete"
						}
						bounds, ok := tt.Find(v.text("sidebar.contextMenu." + key))
						if !ok {
							t.Fatal("review menu did not open")
						}
						tt.Move(bounds.X+bounds.W-8, bounds.Y+bounds.H/2)
						tt.Advance(150 * time.Millisecond)
					}
				}
				if screen != "loading" && !strings.HasPrefix(screen, "empty") && (!tt.HasText("科技与设计") || !tt.HasText("·") || !tt.HasText(v.text("time.never"))) {
					t.Fatal("missing timestamp feedback differs from the retained frontend")
				}
				prefix := "native"
				if screen != "shell" {
					prefix += "-" + screen
				}
				file, err := os.Create(filepath.Join(directory, fmt.Sprintf("%s-%s-%dx%d.png", prefix, theme, size[0], size[1])))
				if err != nil {
					t.Fatal(err)
				}
				encodeErr := png.Encode(file, tt.Image())
				closeErr := file.Close()
				if encodeErr != nil || closeErr != nil {
					t.Fatalf("component image: %v %v", encodeErr, closeErr)
				}
			}
		}
	}
}
