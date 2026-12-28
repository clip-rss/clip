package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func setupTestDB(t *testing.T) *Store {
	// 使用临时数据库
	tmpDir := t.TempDir()
	dbPath := tmpDir + "/test.db"

	// 临时覆盖 dbPathFunc
	originalFunc := dbPathFunc
	dbPathFunc = func() (string, error) {
		return dbPath, nil
	}
	t.Cleanup(func() {
		dbPathFunc = originalFunc
	})

	store, err := New()
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	t.Cleanup(func() {
		store.Close()
		os.Remove(dbPath)
	})

	return store
}

// TestCategoryOperations 测试分类 CRUD
func TestCategoryOperations(t *testing.T) {
	store := setupTestDB(t)

	// 创建根分类
	cat1 := &Category{
		Name:      "技术",
		SortOrder: 1,
	}
	if err := store.CreateCategory(cat1); err != nil {
		t.Fatalf("failed to create category: %v", err)
	}
	if cat1.ID == 0 {
		t.Fatal("category ID should not be 0")
	}

	// 创建子分类
	cat2 := &Category{
		Name:      "前端",
		ParentID:  &cat1.ID,
		SortOrder: 1,
	}
	if err := store.CreateCategory(cat2); err != nil {
		t.Fatalf("failed to create child category: %v", err)
	}

	// 获取分类
	retrieved, err := store.GetCategory(cat1.ID)
	if err != nil {
		t.Fatalf("failed to get category: %v", err)
	}
	if retrieved.Name != "技术" {
		t.Errorf("expected name '技术', got '%s'", retrieved.Name)
	}

	// 列出所有分类
	categories, err := store.ListCategories()
	if err != nil {
		t.Fatalf("failed to list categories: %v", err)
	}
	if len(categories) != 2 {
		t.Errorf("expected 2 categories, got %d", len(categories))
	}

	// 列出根分类
	rootCats, err := store.ListRootCategories()
	if err != nil {
		t.Fatalf("failed to list root categories: %v", err)
	}
	if len(rootCats) != 1 {
		t.Errorf("expected 1 root category, got %d", len(rootCats))
	}

	// 列出子分类
	childCats, err := store.ListChildCategories(cat1.ID)
	if err != nil {
		t.Fatalf("failed to list child categories: %v", err)
	}
	if len(childCats) != 1 {
		t.Errorf("expected 1 child category, got %d", len(childCats))
	}

	// 更新分类
	cat1.Name = "技术类"
	if err := store.UpdateCategory(cat1); err != nil {
		t.Fatalf("failed to update category: %v", err)
	}
	updated, _ := store.GetCategory(cat1.ID)
	if updated.Name != "技术类" {
		t.Errorf("expected updated name '技术类', got '%s'", updated.Name)
	}

	// 删除分类（级联删除子分类）
	if err := store.DeleteCategory(cat1.ID); err != nil {
		t.Fatalf("failed to delete category: %v", err)
	}

	// 验证删除
	categories, _ = store.ListCategories()
	if len(categories) != 0 {
		t.Errorf("expected 0 categories after deletion, got %d", len(categories))
	}
}

// TestFeedOperations 测试订阅源 CRUD
func TestFeedOperations(t *testing.T) {
	store := setupTestDB(t)

	// 创建分类
	cat := &Category{Name: "新闻", SortOrder: 1}
	store.CreateCategory(cat)

	// 创建订阅源
	feed := &Feed{
		URL:            "https://example.com/feed.xml",
		Title:          "Example Feed",
		Description:    "An example RSS feed",
		Link:           "https://example.com",
		Icon:           "https://example.com/favicon.ico",
		CategoryID:     &cat.ID,
		UpdateInterval: 30,
		MaxItems:       100,
		Status:         "active",
	}
	if err := store.CreateFeed(feed); err != nil {
		t.Fatalf("failed to create feed: %v", err)
	}
	if feed.ID == 0 {
		t.Fatal("feed ID should not be 0")
	}

	// 根据 ID 获取
	retrieved, err := store.GetFeed(feed.ID)
	if err != nil {
		t.Fatalf("failed to get feed: %v", err)
	}
	if retrieved.Title != "Example Feed" {
		t.Errorf("expected title 'Example Feed', got '%s'", retrieved.Title)
	}

	// 根据 URL 获取
	byURL, err := store.GetFeedByURL(feed.URL)
	if err != nil {
		t.Fatalf("failed to get feed by URL: %v", err)
	}
	if byURL.ID != feed.ID {
		t.Errorf("expected ID %d, got %d", feed.ID, byURL.ID)
	}

	// 列出所有订阅源
	feeds, err := store.ListFeeds()
	if err != nil {
		t.Fatalf("failed to list feeds: %v", err)
	}
	if len(feeds) != 1 {
		t.Errorf("expected 1 feed, got %d", len(feeds))
	}

	// 列出带未读计数的订阅源
	feedsWithUnread, err := store.ListFeedsWithUnread()
	if err != nil {
		t.Fatalf("failed to list feeds with unread: %v", err)
	}
	if len(feedsWithUnread) != 1 {
		t.Errorf("expected 1 feed, got %d", len(feedsWithUnread))
	}
	if feedsWithUnread[0].UnreadCount != 0 {
		t.Errorf("expected 0 unread, got %d", feedsWithUnread[0].UnreadCount)
	}

	// 更新订阅源
	feed.URL = "https://example.com/updated.xml"
	feed.Title = "Updated Feed"
	if err := store.UpdateFeed(feed); err != nil {
		t.Fatalf("failed to update feed: %v", err)
	}
	updated, _ := store.GetFeed(feed.ID)
	if updated.URL != "https://example.com/updated.xml" {
		t.Errorf("expected updated url, got '%s'", updated.URL)
	}
	if updated.Title != "Updated Feed" {
		t.Errorf("expected updated title, got '%s'", updated.Title)
	}

	// 更新状态
	if err := store.UpdateFeedStatus(feed.ID, "paused"); err != nil {
		t.Fatalf("failed to update feed status: %v", err)
	}
	updated, _ = store.GetFeed(feed.ID)
	if updated.Status != "paused" {
		t.Errorf("expected status 'paused', got '%s'", updated.Status)
	}

	// 更新错误
	if err := store.UpdateFeedError(feed.ID, "connection timeout"); err != nil {
		t.Fatalf("failed to update feed error: %v", err)
	}
	updated, _ = store.GetFeed(feed.ID)
	if updated.ErrorCount != 1 {
		t.Errorf("expected error count 1, got %d", updated.ErrorCount)
	}

	// 重置错误
	if err := store.ResetFeedError(feed.ID); err != nil {
		t.Fatalf("failed to reset feed error: %v", err)
	}
	updated, _ = store.GetFeed(feed.ID)
	if updated.ErrorCount != 0 {
		t.Errorf("expected error count 0, got %d", updated.ErrorCount)
	}

	// 删除订阅源
	if err := store.DeleteFeed(feed.ID); err != nil {
		t.Fatalf("failed to delete feed: %v", err)
	}

	// 验证删除
	_, err = store.GetFeed(feed.ID)
	if err == nil {
		t.Error("expected error when getting deleted feed")
	}
}

// TestItemOperations 测试文章 CRUD
func TestItemOperations(t *testing.T) {
	store := setupTestDB(t)

	// 创建订阅源
	feed := &Feed{
		URL:            "https://example.com/feed.xml",
		Title:          "Example Feed",
		UpdateInterval: 30,
		MaxItems:       100,
		Status:         "active",
	}
	store.CreateFeed(feed)

	// 创建文章
	now := time.Now()
	item := &Item{
		FeedID:      feed.ID,
		Title:       "Test Article",
		Author:      "John Doe",
		PublishedAt: now,
		URL:         "https://example.com/article1",
		Content:     "This is the content",
		Summary:     "This is the summary",
		IsRead:      false,
		IsStarred:   false,
	}
	if err := store.CreateItem(item); err != nil {
		t.Fatalf("failed to create item: %v", err)
	}
	if item.ID == 0 {
		t.Fatal("item ID should not be 0")
	}

	// 测试 CreateItemIfNotExists
	item2 := &Item{
		FeedID:      feed.ID,
		Title:       "Test Article 2",
		URL:         "https://example.com/article1", // 相同 URL
		PublishedAt: now,
	}
	created, err := store.CreateItemIfNotExists(item2)
	if err != nil {
		t.Fatalf("failed to create item if not exists: %v", err)
	}
	if created {
		t.Error("expected item not to be created (duplicate URL)")
	}

	// 获取文章
	retrieved, err := store.GetItem(item.ID)
	if err != nil {
		t.Fatalf("failed to get item: %v", err)
	}
	if retrieved.Title != "Test Article" {
		t.Errorf("expected title 'Test Article', got '%s'", retrieved.Title)
	}

	// 列出订阅源的文章
	items, err := store.ListItemsByFeed(feed.ID, 10, 0)
	if err != nil {
		t.Fatalf("failed to list items: %v", err)
	}
	if len(items) != 1 {
		t.Errorf("expected 1 item, got %d", len(items))
	}

	// 标记为已读
	if err := store.MarkItemAsRead(item.ID); err != nil {
		t.Fatalf("failed to mark item as read: %v", err)
	}
	updated, _ := store.GetItem(item.ID)
	if !updated.IsRead {
		t.Error("expected item to be marked as read")
	}

	// 标记为未读
	if err := store.MarkItemAsUnread(item.ID); err != nil {
		t.Fatalf("failed to mark item as unread: %v", err)
	}
	updated, _ = store.GetItem(item.ID)
	if updated.IsRead {
		t.Error("expected item to be marked as unread")
	}

	// 切换星标
	if err := store.ToggleItemStar(item.ID); err != nil {
		t.Fatalf("failed to toggle star: %v", err)
	}
	updated, _ = store.GetItem(item.ID)
	if !updated.IsStarred {
		t.Error("expected item to be starred")
	}

	// 更新笔记
	if err := store.UpdateItemNote(item.ID, "My note"); err != nil {
		t.Fatalf("failed to update note: %v", err)
	}
	updated, _ = store.GetItem(item.ID)
	if updated.Note != "My note" {
		t.Errorf("expected note 'My note', got '%s'", updated.Note)
	}

	// 获取未读计数
	count, err := store.GetUnreadCount()
	if err != nil {
		t.Fatalf("failed to get unread count: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 unread, got %d", count)
	}

	// 批量标记已读
	if err := store.MarkItemsAsRead([]int64{item.ID}); err != nil {
		t.Fatalf("failed to mark items as read: %v", err)
	}
	count, _ = store.GetUnreadCount()
	if count != 0 {
		t.Errorf("expected 0 unread after batch mark, got %d", count)
	}

	// 删除文章
	if err := store.DeleteItem(item.ID); err != nil {
		t.Fatalf("failed to delete item: %v", err)
	}

	// 验证删除
	_, err = store.GetItem(item.ID)
	if err == nil {
		t.Error("expected error when getting deleted item")
	}
}

// TestSearchItems 测试全文搜索
func TestSearchItems(t *testing.T) {
	store := setupTestDB(t)

	// 创建订阅源
	feed := &Feed{
		URL:            "https://example.com/feed.xml",
		Title:          "Example Feed",
		UpdateInterval: 30,
		MaxItems:       100,
		Status:         "active",
	}
	store.CreateFeed(feed)

	// 创建多篇文章
	items := []*Item{
		{
			FeedID:      feed.ID,
			Title:       "Go Programming Tutorial",
			Summary:     "Learn Go language basics",
			URL:         "https://example.com/go-tutorial",
			PublishedAt: time.Now(),
		},
		{
			FeedID:      feed.ID,
			Title:       "React Hooks Guide",
			Summary:     "Modern React development",
			URL:         "https://example.com/react-hooks",
			PublishedAt: time.Now(),
		},
		{
			FeedID:      feed.ID,
			Title:       "Database Optimization",
			Summary:     "How to optimize database queries",
			URL:         "https://example.com/db-optimization",
			PublishedAt: time.Now(),
		},
	}

	for _, item := range items {
		store.CreateItem(item)
	}

	// 搜索包含 "Go" 的文章
	results, err := store.SearchItems("Go", 10, 0)
	if err != nil {
		t.Fatalf("failed to search items: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 result for 'Go', got %d", len(results))
	}

	// 搜索包含 "React" 的文章
	results, err = store.SearchItems("React", 10, 0)
	if err != nil {
		t.Fatalf("failed to search items: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 result for 'React', got %d", len(results))
	}
}

// TestBatchOperations 测试批量操作
func TestBatchOperations(t *testing.T) {
	store := setupTestDB(t)

	// 创建订阅源
	feed := &Feed{
		URL:            "https://example.com/feed.xml",
		Title:          "Example Feed",
		UpdateInterval: 30,
		MaxItems:       100,
		Status:         "active",
	}
	store.CreateFeed(feed)

	// 创建多篇文章
	var itemIDs []int64
	for i := 0; i < 5; i++ {
		item := &Item{
			FeedID:      feed.ID,
			Title:       "Article " + string(rune('A'+i)),
			URL:         "https://example.com/article" + string(rune('0'+i)),
			PublishedAt: time.Now(),
			IsRead:      false,
		}
		store.CreateItem(item)
		itemIDs = append(itemIDs, item.ID)
	}

	// 批量标记已读
	if err := store.MarkItemsAsRead(itemIDs[:3]); err != nil {
		t.Fatalf("failed to batch mark as read: %v", err)
	}

	// 验证未读数
	count, _ := store.GetUnreadCount()
	if count != 2 {
		t.Errorf("expected 2 unread after batch mark, got %d", count)
	}

	// 标记整个订阅源为已读
	if err := store.MarkAllAsReadByFeed(feed.ID); err != nil {
		t.Fatalf("failed to mark all as read by feed: %v", err)
	}

	count, _ = store.GetUnreadCount()
	if count != 0 {
		t.Errorf("expected 0 unread after mark all, got %d", count)
	}

	// 批量标记未读
	if err := store.MarkItemsAsUnread(itemIDs); err != nil {
		t.Fatalf("failed to batch mark as unread: %v", err)
	}

	count, _ = store.GetUnreadCount()
	if count != 5 {
		t.Errorf("expected 5 unread after batch unmark, got %d", count)
	}
}

// seedSearchItems 建一个源并插入若干用于搜索测试的文章。
func seedSearchItems(t *testing.T, store *Store, titles []string) int64 {
	t.Helper()
	feed := &Feed{URL: "https://s.example/feed", Title: "S", UpdateInterval: 30, MaxItems: 100, Status: "active"}
	if err := store.CreateFeed(feed); err != nil {
		t.Fatalf("CreateFeed: %v", err)
	}
	for i, title := range titles {
		it := &Item{
			FeedID:      feed.ID,
			Title:       title,
			URL:         fmt.Sprintf("https://s.example/%d", i),
			PublishedAt: time.Now(),
		}
		if err := store.CreateItem(it); err != nil {
			t.Fatalf("CreateItem: %v", err)
		}
	}
	return feed.ID
}

// TestSearchChineseSubstring 中文子串：2 字走 LIKE、≥3 字走 FTS，均应命中。
func TestSearchChineseSubstring(t *testing.T) {
	store := setupTestDB(t)
	seedSearchItems(t, store, []string{
		"科技爱好者周刊第 400 期",
		"前端每周清单",
		"数据库优化实践",
	})

	cases := []struct {
		kw   string
		want int
	}{
		{"周刊", 1},   // 2 字 → LIKE
		{"爱好者", 1},  // 3 字 → FTS
		{"科技爱好", 1}, // 4 字 → FTS
		{"清单", 1},   // 2 字 → LIKE
		{"不存在的词", 0},
	}
	for _, c := range cases {
		got, err := store.SearchItems(c.kw, 10, 0)
		if err != nil {
			t.Fatalf("SearchItems(%q): %v", c.kw, err)
		}
		if len(got) != c.want {
			t.Errorf("SearchItems(%q) = %d, want %d", c.kw, len(got), c.want)
		}
	}
}

// TestSearchEnglishCaseInsensitive 英文大小写不敏感。
func TestSearchEnglishCaseInsensitive(t *testing.T) {
	store := setupTestDB(t)
	seedSearchItems(t, store, []string{"Swift Concurrency Guide", "Go Modules"})

	for _, kw := range []string{"Swift", "swift", "SWIFT", "concurrency"} {
		got, err := store.SearchItems(kw, 10, 0)
		if err != nil {
			t.Fatalf("SearchItems(%q): %v", kw, err)
		}
		if len(got) != 1 {
			t.Errorf("SearchItems(%q) = %d, want 1", kw, len(got))
		}
	}
}

// TestSearchSpecialCharsNoError 含 FTS 语法字符的输入不应报错。
func TestSearchSpecialCharsNoError(t *testing.T) {
	store := setupTestDB(t)
	seedSearchItems(t, store, []string{`Title with "quotes" and dash-here`})

	for _, kw := range []string{`"`, `a"b`, `c-d`, `*`, `foo:bar`, `(x)`} {
		if _, err := store.SearchItems(kw, 10, 0); err != nil {
			t.Errorf("SearchItems(%q) unexpected error: %v", kw, err)
		}
	}
}

// TestSearchMultiTokenAND 多 token 之间为 AND。
func TestSearchMultiTokenAND(t *testing.T) {
	store := setupTestDB(t)
	seedSearchItems(t, store, []string{
		"科技爱好者周刊 Swift 专题",
		"科技爱好者周刊 React 专题",
	})

	// 两个都 ≥3 字 → FTS AND
	got, err := store.SearchItems("爱好者 Swift", 10, 0)
	if err != nil {
		t.Fatalf("SearchItems: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("AND search = %d, want 1", len(got))
	}

	// 含 2 字短词 → LIKE AND
	got, err = store.SearchItems("周刊 React", 10, 0)
	if err != nil {
		t.Fatalf("SearchItems: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("AND search (like) = %d, want 1", len(got))
	}
}

// TestFTSMigrationRebuildsIndex 迁移后 user_version 应为 1，且已有文章可被搜索到。
func TestFTSMigrationRebuildsIndex(t *testing.T) {
	store := setupTestDB(t)
	seedSearchItems(t, store, []string{"科技爱好者周刊"})

	var version int
	if err := store.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	if version != 2 {
		t.Errorf("user_version = %d, want 2", version)
	}

	// 再次运行迁移应是 no-op（不报错、版本不变）。
	if err := store.migrateFTSTokenizer(); err != nil {
		t.Fatalf("re-run migrateFTSTokenizer: %v", err)
	}
	if err := store.migrateDropFeedURLConstraint(); err != nil {
		t.Fatalf("re-run migrateDropFeedURLConstraint: %v", err)
	}
}

// TestStorePath 返回的路径应指向初始化时的数据库文件。
func TestStorePath(t *testing.T) {
	store := setupTestDB(t)
	if filepath.Base(store.Path()) != "test.db" {
		t.Errorf("Path() = %q, want .../test.db", store.Path())
	}
}

// TestStageAndApplyRestore 暂存备份后，下次启动应换入新库，并清理暂存文件。
func TestStageAndApplyRestore(t *testing.T) {
	st := setupTestDB(t) // dbPathFunc 已指向该临时库
	if err := st.CreateFeed(&Feed{URL: "https://old.example/feed", Title: "OLD", UpdateInterval: 30, MaxItems: 100, Status: "active"}); err != nil {
		t.Fatalf("seed OLD: %v", err)
	}
	dbPath := st.Path()

	// 构造一个含 NEW 源的备份库。
	backupPath := filepath.Join(t.TempDir(), "backup.db")
	bk, err := NewWithPath(backupPath)
	if err != nil {
		t.Fatalf("create backup store: %v", err)
	}
	if err := bk.CreateFeed(&Feed{URL: "https://new.example/feed", Title: "NEW", UpdateInterval: 30, MaxItems: 100, Status: "active"}); err != nil {
		t.Fatalf("seed NEW: %v", err)
	}
	bk.Close()

	// 暂存恢复并关闭当前库。
	if err := st.StageRestore(backupPath, nil); err != nil {
		t.Fatalf("StageRestore: %v", err)
	}
	st.Close()

	// 再次启动：applyPendingRestore 应换入备份库。
	st2, err := New()
	if err != nil {
		t.Fatalf("reopen after restore: %v", err)
	}
	t.Cleanup(func() { st2.Close() })

	feeds, err := st2.ListFeeds()
	if err != nil {
		t.Fatalf("ListFeeds: %v", err)
	}
	if len(feeds) != 1 || feeds[0].Title != "NEW" {
		t.Errorf("after restore feeds = %+v, want one 'NEW'", feeds)
	}
	if _, err := os.Stat(dbPath + pendingRestoreSuffix); !os.IsNotExist(err) {
		t.Errorf("pending file should be removed, stat err = %v", err)
	}
}

// TestStageRestoreRejectsInvalid 非 Clip 数据库不应被暂存。
func TestStageRestoreRejectsInvalid(t *testing.T) {
	st := setupTestDB(t)

	bogus := filepath.Join(t.TempDir(), "bogus.db")
	if err := os.WriteFile(bogus, []byte("not a sqlite db"), 0644); err != nil {
		t.Fatalf("write bogus: %v", err)
	}
	if err := st.StageRestore(bogus, nil); err == nil {
		t.Error("StageRestore should reject a non-clip database")
	}
	if _, err := os.Stat(st.Path() + pendingRestoreSuffix); !os.IsNotExist(err) {
		t.Error("no pending file should be staged on invalid input")
	}
}

// TestStageRestoreReportsProgress 恢复暂存应按「校验一次 → 复制若干次」上报进度，
// 且末次复制回调必为 100%。46 MB 级的库实测校验约 2.5 s、复制约 0.24 s，
// 校验段没有可细分的进度，因此只断言它恰好出现一次且 copied 为 0。
func TestStageRestoreReportsProgress(t *testing.T) {
	st := setupTestDB(t)

	backupPath := filepath.Join(t.TempDir(), "backup.db")
	bk, err := NewWithPath(backupPath)
	if err != nil {
		t.Fatalf("create backup store: %v", err)
	}
	if err := bk.CreateFeed(&Feed{URL: "https://new.example/feed", Title: "NEW", UpdateInterval: 30, MaxItems: 100, Status: "active"}); err != nil {
		t.Fatalf("seed NEW: %v", err)
	}
	bk.Close()

	type call struct {
		phase         string
		copied, total int64
	}
	var calls []call
	if err := st.StageRestore(backupPath, func(phase string, copied, total int64) {
		calls = append(calls, call{phase, copied, total})
	}); err != nil {
		t.Fatalf("StageRestore: %v", err)
	}

	if len(calls) == 0 {
		t.Fatal("progress callback was never called")
	}
	first := calls[0]
	if first.phase != RestorePhaseValidating || first.copied != 0 {
		t.Errorf("first call = %+v, want validating with copied 0", first)
	}
	// 校验阶段只出现一次，之后全部是复制段。
	for i, c := range calls[1:] {
		if c.phase != RestorePhaseCopying {
			t.Errorf("call[%d] phase = %q, want %q", i+1, c.phase, RestorePhaseCopying)
		}
		if c.total != first.total {
			t.Errorf("call[%d] total = %d, want %d", i+1, c.total, first.total)
		}
	}
	last := calls[len(calls)-1]
	if last.phase != RestorePhaseCopying || last.total <= 0 || last.copied != last.total {
		t.Errorf("last call = %+v, want copying at 100%%", last)
	}
}

func TestSchedulingMetadataMigrationFromExistingDatabase(t *testing.T) {
	st := setupTestDB(t)
	feed := &Feed{URL: "https://example.com/feed", Title: "feed", UpdateInterval: 30, MaxItems: 100, Status: "active"}
	if err := st.CreateFeed(feed); err != nil {
		t.Fatal(err)
	}
	checkedAt := time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC)
	if err := st.UpdateFeedLastUpdated(feed.ID, checkedAt); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateItem(&Item{
		FeedID: feed.ID, Title: "item", URL: "https://example.com/1", PublishedAt: checkedAt,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := st.db.Exec(`DROP TABLE seen_items`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`ALTER TABLE feeds DROP COLUMN last_attempted`); err != nil {
		t.Fatal(err)
	}
	if err := st.migrateSchedulingMetadata(); err != nil {
		t.Fatalf("migrateSchedulingMetadata: %v", err)
	}

	got, err := st.GetFeed(feed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastAttempted == nil || !got.LastAttempted.Equal(checkedAt) {
		t.Fatalf("lastAttempted = %v, want %v", got.LastAttempted, checkedAt)
	}
	var seen int
	if err := st.db.QueryRow(
		`SELECT COUNT(*) FROM seen_items WHERE feed_id = ? AND item_key = ?`,
		feed.ID,
		"url:https://example.com/1",
	).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if seen != 1 {
		t.Fatalf("backfilled seen rows = %d, want 1", seen)
	}
}

func TestApplyFeedRefreshRollsBackOnWriteFailure(t *testing.T) {
	st := setupTestDB(t)
	feed := &Feed{URL: "https://example.com/feed", Title: "feed", UpdateInterval: 30, MaxItems: 100, Status: "active"}
	if err := st.CreateFeed(feed); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`
		CREATE TRIGGER reject_refreshed_item BEFORE INSERT ON items BEGIN
			SELECT RAISE(ABORT, 'simulated write failure');
		END
	`); err != nil {
		t.Fatal(err)
	}
	checkedAt := time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC)
	_, err := st.ApplyFeedRefresh(feed.ID, checkedAt, []RefreshItem{{
		Item: &Item{FeedID: feed.ID, Title: "item", URL: "https://example.com/1", PublishedAt: checkedAt},
		Keys: []string{"guid:item-1", "url:https://example.com/1"},
	}}, 100)
	if err == nil {
		t.Fatal("ApplyFeedRefresh should report the write failure")
	}

	got, err := st.GetFeed(feed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastUpdated != nil || got.LastAttempted != nil {
		t.Fatalf("failed transaction advanced feed timestamps: %+v", got)
	}
	var seen int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM seen_items WHERE feed_id = ?`, feed.ID).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if seen != 0 {
		t.Fatalf("failed transaction retained %d seen keys", seen)
	}
}

func TestApplyFeedRefreshTrimsCandidatesBeforeInsertAndRemembersKeys(t *testing.T) {
	st := setupTestDB(t)
	feed := &Feed{URL: "https://example.com/feed", Title: "feed", UpdateInterval: 30, MaxItems: 3, Status: "active"}
	if err := st.CreateFeed(feed); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC)
	existing := &Item{FeedID: feed.ID, Title: "existing", URL: "https://example.com/existing", PublishedAt: base.Add(time.Hour)}
	if err := st.CreateItem(existing); err != nil {
		t.Fatal(err)
	}
	makeCandidate := func(title string, hours int) RefreshItem {
		return RefreshItem{
			Item: &Item{FeedID: feed.ID, Title: title, URL: "https://example.com/" + title, PublishedAt: base.Add(time.Duration(hours) * time.Hour)},
			Keys: []string{"guid:" + title, "url:https://example.com/" + title},
		}
	}
	checkedAt := base.Add(6 * time.Hour)
	created, err := st.ApplyFeedRefresh(feed.ID, checkedAt, []RefreshItem{
		makeCandidate("oldest", 2),
		makeCandidate("newest", 5),
		makeCandidate("middle", 3),
		makeCandidate("second", 4),
	}, feed.MaxItems)
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 3 {
		t.Fatalf("created items = %d, want 3", len(created))
	}
	for _, item := range created {
		if item.Title == "oldest" {
			t.Fatal("candidate beyond maxItems was inserted and reported as new")
		}
	}
	var titles []string
	rows, err := st.db.Query(`SELECT title FROM items WHERE feed_id = ? ORDER BY published_at DESC`, feed.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			t.Fatal(err)
		}
		titles = append(titles, title)
	}
	rows.Close()
	want := []string{"newest", "second", "middle"}
	if len(titles) != len(want) {
		t.Fatalf("retained titles = %v, want %v", titles, want)
	}
	for i := range want {
		if titles[i] != want[i] {
			t.Fatalf("retained titles = %v, want %v", titles, want)
		}
	}
	var seen int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM seen_items WHERE feed_id = ? AND item_key = ?`, feed.ID, "guid:oldest").Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if seen != 1 {
		t.Fatalf("trimmed candidate key was not remembered: seen = %d", seen)
	}
	again, err := st.ApplyFeedRefresh(feed.ID, checkedAt.Add(time.Hour), []RefreshItem{makeCandidate("oldest", 2)}, feed.MaxItems)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("trimmed candidate reappeared as new: %+v", again)
	}
}

// TestListNotedItemsLight 有笔记筛选端点：只返回 note 非空的文章，且按发布时间倒序。
// 空白笔记（空串 / 纯空格）视为无笔记——与前端 it.note.trim() !== '' 的判定对齐。
func TestListNotedItemsLight(t *testing.T) {
	st := setupTestDB(t)

	feed := &Feed{URL: "https://noted.example/feed", Title: "NOTED", UpdateInterval: 30, MaxItems: 100, Status: "active"}
	if err := st.CreateFeed(feed); err != nil {
		t.Fatalf("seed feed: %v", err)
	}

	base := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	seed := func(title, note string, day int) *Item {
		it := &Item{
			FeedID:      feed.ID,
			Title:       title,
			URL:         "https://noted.example/" + title,
			PublishedAt: base.AddDate(0, 0, day),
			Note:        note,
		}
		if err := st.CreateItem(it); err != nil {
			t.Fatalf("seed item %s: %v", title, err)
		}
		return it
	}

	seed("plain", "", 0)
	seed("spaces", "   ", 1)
	older := seed("older-note", "早的笔记", 2)
	newer := seed("newer-note", "晚的笔记", 3)

	items, err := st.ListNotedItemsLight(10, 0)
	if err != nil {
		t.Fatalf("ListNotedItemsLight: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 noted items, got %d", len(items))
	}
	// published_at DESC：新的在前
	if items[0].ID != newer.ID || items[1].ID != older.ID {
		t.Errorf("expected [%d %d], got [%d %d]", newer.ID, older.ID, items[0].ID, items[1].ID)
	}
	if items[0].Note != "晚的笔记" {
		t.Errorf("expected note carried into ItemLight, got %q", items[0].Note)
	}
}
