package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// ItemSummary 是一篇文章在某一配置下的 AI 摘要缓存行。
type ItemSummary struct {
	ItemID        int64
	Provider      string
	Model         string
	PromptVersion int
	Language      string
	Text          string
}

// GetItemSummary 读取命中配置四元组的缓存；不存在时返回 ErrItemSummaryNotFound。
func (s *Store) GetItemSummary(itemID int64, provider, model string, promptVersion int, language string) (*ItemSummary, error) {
	query := `
		SELECT item_id, provider, model, prompt_version, language, text
		FROM item_summaries
		WHERE item_id = ? AND provider = ? AND model = ? AND prompt_version = ? AND language = ?
	`
	row := &ItemSummary{}
	err := s.db.QueryRow(query, itemID, provider, model, promptVersion, language).Scan(
		&row.ItemID, &row.Provider, &row.Model, &row.PromptVersion, &row.Language, &row.Text,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrItemSummaryNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read item summary: %w", err)
	}
	return row, nil
}

// ErrItemSummaryNotFound 表示没有命中配置的摘要缓存。
var ErrItemSummaryNotFound = errors.New("item summary not found")

// SaveItemSummary 写入或覆盖命中配置四元组的摘要行。
func (s *Store) SaveItemSummary(row ItemSummary) error {
	query := `
		INSERT INTO item_summaries (item_id, provider, model, prompt_version, language, text)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(item_id, provider, model, prompt_version, language)
		DO UPDATE SET text = excluded.text, created_at = CURRENT_TIMESTAMP
	`
	if _, err := s.db.Exec(query, row.ItemID, row.Provider, row.Model, row.PromptVersion, row.Language, row.Text); err != nil {
		return fmt.Errorf("failed to save item summary: %w", err)
	}
	return nil
}

// PruneItemSummaries 删除某篇文章除当前配置外的摘要行，避免换模型后旧结果残留。
func (s *Store) PruneItemSummaries(itemID int64, provider, model string, promptVersion int, language string) error {
	_, err := s.db.Exec(`
		DELETE FROM item_summaries
		WHERE item_id = ? AND NOT (provider = ? AND model = ? AND prompt_version = ? AND language = ?)
	`, itemID, provider, model, promptVersion, language)
	if err != nil {
		return fmt.Errorf("failed to prune item summaries: %w", err)
	}
	return nil
}

// DeleteItemSummary 删除某篇文章在指定配置下的摘要缓存。
func (s *Store) DeleteItemSummary(itemID int64, provider, model string, promptVersion int, language string) error {
	_, err := s.db.Exec(`
		DELETE FROM item_summaries
		WHERE item_id = ? AND provider = ? AND model = ? AND prompt_version = ? AND language = ?
	`, itemID, provider, model, promptVersion, language)
	if err != nil {
		return fmt.Errorf("failed to delete item summary: %w", err)
	}
	return nil
}
