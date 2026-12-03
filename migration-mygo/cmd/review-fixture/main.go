// review-fixture creates synthetic data in a new, isolated directory only.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
)

func main() {
	directory := flag.String("out", "", "new isolated directory; existing directories are refused")
	at := flag.String("at", "2026-11-20T04:00:00Z", "fixed article time anchor, RFC3339")
	serve := flag.String("serve", "", "serve local RSS review endpoints, e.g. 127.0.0.1:8844; does not write a profile")
	reader := flag.Bool("reader", false, "add structured phase 05 reading samples to the new isolated profile")
	readerOrigin := flag.String("reader-origin", "", "optional loopback review server for media and full-text samples")
	theme := flag.String("theme", "", "optional native settings review theme: light/dark/system")
	language := flag.String("language", "", "optional native settings review language: zh/zh-TW/en")
	flag.Parse()
	anchor, err := time.Parse(time.RFC3339, *at)
	if err == nil {
		if *serve != "" {
			err = serveFixture(*serve, anchor)
		} else {
			err = createFixture(*directory, anchor)
			if err == nil && (*theme != "" || *language != "") {
				err = configureReviewAppearance(*directory, *theme, *language)
			}
			if err == nil && *reader {
				err = addReaderFixture(*directory, anchor)
				if err == nil && *readerOrigin != "" {
					err = addReaderMediaFixture(*directory, *readerOrigin, anchor)
				}
			}
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func configureReviewAppearance(directory, theme, language string) error {
	if theme != "" && theme != "light" && theme != "dark" && theme != "system" {
		return fmt.Errorf("invalid review theme")
	}
	if language != "" && language != "zh" && language != "zh-TW" && language != "en" {
		return fmt.Errorf("invalid review language")
	}
	db, err := store.OpenAt(filepath.Join(directory, "clip.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	settings, err := db.GetSettings()
	if err != nil {
		return err
	}
	if theme != "" {
		settings.Theme = theme
	}
	if language != "" {
		settings.Language = language
	}
	return db.UpdateSettings(settings)
}

func createFixture(directory string, anchor time.Time) (result error) {
	production, err := clipruntime.ResolvePaths()
	if err != nil {
		return err
	}
	paths, err := clipruntime.IsolatedPaths(directory, production)
	if err != nil {
		return err
	}
	// Exclusive directory creation also prevents modifying an earlier review run.
	if err := os.Mkdir(paths.Root, 0755); err != nil {
		return fmt.Errorf("fixture requires a new directory: %w", err)
	}
	db, err := store.OpenAt(paths.Database)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); result == nil {
			result = err
		}
	}()
	settings := store.DefaultSettings()
	settings.Theme, settings.Language, settings.AutoMarkReadDelay = "light", "zh", -1
	settings.NotificationMode, settings.ShowUnreadBadge = store.NotifyOff, false
	if err := db.UpdateSettings(settings); err != nil {
		return err
	}
	parent := store.Category{Name: "阅读 / Reading"}
	if err := db.CreateCategory(&parent); err != nil {
		return err
	}
	child := store.Category{Name: "设计与技术 / Design and technology", ParentID: &parent.ID}
	if err := db.CreateCategory(&child); err != nil {
		return err
	}
	for feedIndex, title := range []string{"每日阅读 / Daily reading", "很长的订阅名称 / A deliberately long subscription name for truncation review", "无摘要 / No summary", "错误订阅 / Failed feed"} {
		feed := store.Feed{URL: fmt.Sprintf("https://review.invalid/feed/%d", feedIndex), Title: title, Status: "paused", UpdateInterval: 60, MaxItems: 2000}
		if feedIndex < 2 {
			feed.CategoryID = &child.ID
		}
		if err := db.CreateFeed(&feed); err != nil {
			return err
		}
		if feedIndex == 3 {
			if err := db.UpdateFeedError(feed.ID, "合成错误 / Synthetic error: remote server unavailable; "+strings.Repeat("diagnostic detail ", 20)); err != nil {
				return err
			}
		}
		for index := 0; index < 150; index++ {
			item := store.Item{FeedID: feed.ID, Title: fmt.Sprintf("%03d · 阅读与设计 / Reading and design — 长标题中英混排", index+1), URL: fmt.Sprintf("https://review.invalid/article/%d/%d", feedIndex, index), PublishedAt: anchor.Add(-time.Duration(index) * time.Hour), Summary: "用于核对两行摘要、快捷操作和长列表。Synthetic review text for layout and scrolling.", Content: "<p>合成审阅正文 / Synthetic review content.</p>", IsRead: index%3 == 0, IsStarred: index%7 == 0}
			if feedIndex == 2 {
				item.Summary = ""
			}
			if index%11 == 0 {
				item.Note = "合成笔记 / Synthetic note"
			}
			if err := db.CreateItem(&item); err != nil {
				return err
			}
		}
	}
	state := clipruntime.UIState{WindowWidth: 1200, WindowHeight: 800, SidebarWidth: 260, ListWidth: 380, SearchHistory: []string{"阅读", "design", "无匹配词 no-match"}}
	if err := db.SetJSONSetting("native_ui_v1", state); err != nil {
		return err
	}
	manifest := fmt.Sprintf("Synthetic phase 04A fixture\nAnchor: %s\nFeeds: 4\nCategories: 2\nArticles: 600\nNo real user data. All feeds paused; review.invalid is intentionally non-resolving.\n", anchor.Format(time.RFC3339))
	return os.WriteFile(filepath.Join(paths.Root, "FIXTURE.txt"), []byte(manifest), 0644)
}
