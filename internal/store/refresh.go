package store

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

// RecordFeedFailure 原子记录一次失败的抓取尝试，供调度器计算下一次退避时间。
func (s *Store) RecordFeedFailure(id int64, attemptedAt time.Time, errMsg string) error {
	result, err := s.db.Exec(`
		UPDATE feeds
		SET last_attempted = ?, error_count = error_count + 1,
		    last_error = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, attemptedAt, errMsg, id)
	if err != nil {
		return fmt.Errorf("failed to record feed failure: %w", err)
	}
	return requireAffectedFeed(result)
}

// MarkFeedNotModified 原子完成一次 304 检查并清除之前的错误状态。
func (s *Store) MarkFeedNotModified(id int64, checkedAt time.Time) error {
	result, err := s.db.Exec(`
		UPDATE feeds
		SET last_updated = ?, last_attempted = ?, error_count = 0,
		    last_error = '', updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, checkedAt, checkedAt, id)
	if err != nil {
		return fmt.Errorf("failed to mark feed not modified: %w", err)
	}
	return requireAffectedFeed(result)
}

// ApplyFeedRefresh 在一个事务内完成文章去重插入、数量清理及 Feed 成功状态更新。
// 返回本次新建且清理后仍保留的文章，供事件和系统通知使用。
//
// 超过 maxItems 的旧条目在插入前就按 published_at DESC, id DESC 截掉，
// 避免先写入再删除、白做 FTS 索引工作；被截掉条目的去重键仍会记录，
// 保证它们以后不会被当成新文章再次上报。
func (s *Store) ApplyFeedRefresh(
	feedID int64,
	checkedAt time.Time,
	items []RefreshItem,
	maxItems int,
) ([]Item, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin feed refresh: %w", err)
	}
	defer tx.Rollback()

	checkStmt, err := tx.Prepare(`SELECT 1 FROM seen_items WHERE feed_id = ? AND item_key = ?`)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare seen item check: %w", err)
	}
	defer checkStmt.Close()
	rememberStmt, err := tx.Prepare(`INSERT OR IGNORE INTO seen_items (feed_id, item_key) VALUES (?, ?)`)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare seen item write: %w", err)
	}
	defer rememberStmt.Close()
	insertStmt, err := tx.Prepare(`
		INSERT INTO items (feed_id, title, author, published_at, updated_at, url, content, summary,
		                   enclosure, categories, is_read, is_starred, note)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare refreshed item insert: %w", err)
	}
	defer insertStmt.Close()

	pending := make([]RefreshItem, 0, len(items))
	for _, candidate := range items {
		if candidate.Item == nil {
			continue
		}
		keys := uniqueKeys(candidate.Keys)
		if len(keys) == 0 {
			continue
		}

		seen, err := hasSeenItem(checkStmt, feedID, keys)
		if err != nil {
			return nil, err
		}
		if err := rememberItemKeys(rememberStmt, feedID, keys); err != nil {
			return nil, err
		}
		if seen {
			continue
		}
		pending = append(pending, candidate)
	}

	keep, err := retainedCandidates(tx, feedID, pending, maxItems)
	if err != nil {
		return nil, err
	}
	created := make([]Item, 0, len(pending))
	for i, candidate := range pending {
		if !keep[i] {
			continue
		}
		inserted, err := insertRefreshItem(insertStmt, candidate.Item)
		if err != nil {
			return nil, err
		}
		if inserted {
			created = append(created, *candidate.Item)
		}
	}

	for _, stmt := range []*sql.Stmt{checkStmt, rememberStmt, insertStmt} {
		if err := stmt.Close(); err != nil {
			return nil, fmt.Errorf("failed to close refresh statement: %w", err)
		}
	}

	if maxItems > 0 {
		if _, err := tx.Exec(`
			DELETE FROM items
			WHERE feed_id = ?
			  AND id NOT IN (
			      SELECT id FROM items
			      WHERE feed_id = ?
			      ORDER BY published_at DESC, id DESC
			      LIMIT ?
			  )
		`, feedID, feedID, maxItems); err != nil {
			return nil, fmt.Errorf("failed to cleanup old items: %w", err)
		}
	}

	result, err := tx.Exec(`
		UPDATE feeds
		SET last_updated = ?, last_attempted = ?, error_count = 0,
		    last_error = '', updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, checkedAt, checkedAt, feedID)
	if err != nil {
		return nil, fmt.Errorf("failed to complete feed refresh: %w", err)
	}
	if err := requireAffectedFeed(result); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit feed refresh: %w", err)
	}
	return created, nil
}

// retainedCandidates 计算新条目中哪些会进入清理后的 maxItems 保留集合。
// 现有条目与新条目按 published_at DESC, id DESC 排名（新条目 id 更大，
// 时间相同时排在旧条目前面；新条目之间后插入者 id 更大）。
func retainedCandidates(tx *sql.Tx, feedID int64, pending []RefreshItem, maxItems int) ([]bool, error) {
	keep := make([]bool, len(pending))
	if len(pending) == 0 {
		return keep, nil
	}
	if maxItems <= 0 {
		for i := range keep {
			keep[i] = true
		}
		return keep, nil
	}

	type rankEntry struct {
		publishedAt time.Time
		existingID  int64
		pending     int // -1 表示现有条目
	}
	entries := make([]rankEntry, 0, maxItems+len(pending))
	rows, err := tx.Query(`
		SELECT published_at, id FROM items
		WHERE feed_id = ?
		ORDER BY published_at DESC, id DESC
		LIMIT ?
	`, feedID, maxItems)
	if err != nil {
		return nil, fmt.Errorf("failed to read retained items: %w", err)
	}
	for rows.Next() {
		entry := rankEntry{pending: -1}
		if err := rows.Scan(&entry.publishedAt, &entry.existingID); err != nil {
			rows.Close()
			return nil, fmt.Errorf("failed to scan retained item: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	for i := range pending {
		entries = append(entries, rankEntry{publishedAt: pending[i].Item.PublishedAt, pending: i})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if !a.publishedAt.Equal(b.publishedAt) {
			return a.publishedAt.After(b.publishedAt)
		}
		aNew, bNew := a.pending >= 0, b.pending >= 0
		if aNew != bNew {
			return aNew
		}
		if aNew {
			return a.pending > b.pending
		}
		return a.existingID > b.existingID
	})
	for i := 0; i < len(entries) && i < maxItems; i++ {
		if entries[i].pending >= 0 {
			keep[entries[i].pending] = true
		}
	}
	return keep, nil
}

// hasSeenItem 检查某篇文章此前是否已经入库。
//
// 优先使用 source:（指纹）键做决定性判定：只有 source: 键匹配时才认为 "已见"。
// 仅当条目没有 source: 键（即缺少 GUID 且无法计算指纹）时，才退而使用 url: 键匹配。
// 这避免了 digest 型订阅源（所有条目共享同一链接）被误判为重复。
func hasSeenItem(stmt *sql.Stmt, feedID int64, keys []string) (bool, error) {
	// 第一遍：查 source: 键（指纹）。
	for _, key := range keys {
		if !strings.HasPrefix(key, "source:") {
			continue
		}
		seen, err := checkKey(stmt, feedID, key)
		if err != nil {
			return false, err
		}
		if seen {
			return true, nil
		}
	}
	// 第二遍仅当条目没有任何 source: 键时，才回退到 url: 键。
	hasSource := false
	for _, key := range keys {
		if strings.HasPrefix(key, "source:") {
			hasSource = true
			break
		}
	}
	if !hasSource {
		for _, key := range keys {
			if !strings.HasPrefix(key, "url:") {
				continue
			}
			seen, err := checkKey(stmt, feedID, key)
			if err != nil {
				return false, err
			}
			if seen {
				return true, nil
			}
		}
	}
	return false, nil
}

func checkKey(stmt *sql.Stmt, feedID int64, key string) (bool, error) {
	var one int
	err := stmt.QueryRow(feedID, key).Scan(&one)
	if err == nil {
		return true, nil
	}
	if err != sql.ErrNoRows {
		return false, fmt.Errorf("failed to check seen item: %w", err)
	}
	return false, nil
}

func rememberItemKeys(stmt *sql.Stmt, feedID int64, keys []string) error {
	for _, key := range keys {
		if _, err := stmt.Exec(feedID, key); err != nil {
			return fmt.Errorf("failed to remember seen item: %w", err)
		}
	}
	return nil
}

func insertRefreshItem(stmt *sql.Stmt, item *Item) (bool, error) {
	result, err := stmt.Exec(
		item.FeedID,
		item.Title,
		item.Author,
		item.PublishedAt,
		item.UpdatedAt,
		item.URL,
		item.Content,
		item.Summary,
		item.Enclosure,
		item.Categories,
		item.IsRead,
		item.IsStarred,
		item.Note,
	)
	if err != nil {
		return false, fmt.Errorf("failed to insert refreshed item: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("failed to read refreshed item result: %w", err)
	}
	if rows == 0 {
		return false, nil
	}
	id, err := result.LastInsertId()
	if err != nil {
		return false, fmt.Errorf("failed to get refreshed item id: %w", err)
	}
	item.ID = id
	return true, nil
}

func uniqueKeys(keys []string) []string {
	seen := make(map[string]struct{}, len(keys))
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return out
}

func requireAffectedFeed(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to read affected feed: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("feed not found")
	}
	return nil
}
