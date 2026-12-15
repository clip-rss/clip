package store

import (
	"testing"
	"time"
)

func seedSummaryItem(t *testing.T, s *Store) int64 {
	t.Helper()
	feed := &Feed{URL: "https://summary.example/rss", Title: "S", Status: "paused"}
	if err := s.CreateFeed(feed); err != nil {
		t.Fatal(err)
	}
	item := &Item{FeedID: feed.ID, URL: "https://summary.example/1", Title: "T", PublishedAt: time.Now()}
	if err := s.CreateItem(item); err != nil {
		t.Fatal(err)
	}
	return item.ID
}

func TestItemSummaryRoundTripAndPrune(t *testing.T) {
	s := NewInMemoryForTest(t)
	itemID := seedSummaryItem(t, s)

	if _, err := s.GetItemSummary(itemID, "openai-compatible", "m", 1, "en"); err != ErrItemSummaryNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
	row := ItemSummary{ItemID: itemID, Provider: "openai-compatible", Model: "m", PromptVersion: 1, Language: "en", Text: "- a"}
	if err := s.SaveItemSummary(row); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetItemSummary(itemID, "openai-compatible", "m", 1, "en")
	if err != nil || got.Text != "- a" {
		t.Fatalf("round trip = %+v err=%v", got, err)
	}

	// A different model is a different key.
	if _, err := s.GetItemSummary(itemID, "openai-compatible", "m2", 1, "en"); err != ErrItemSummaryNotFound {
		t.Fatalf("model change should miss cache: %v", err)
	}
	if err := s.SaveItemSummary(ItemSummary{ItemID: itemID, Provider: "openai-compatible", Model: "m2", PromptVersion: 1, Language: "en", Text: "- b"}); err != nil {
		t.Fatal(err)
	}
	// Pruning to m2 removes the m row.
	if err := s.PruneItemSummaries(itemID, "openai-compatible", "m2", 1, "en"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetItemSummary(itemID, "openai-compatible", "m", 1, "en"); err != ErrItemSummaryNotFound {
		t.Fatal("prune did not remove other-model row")
	}
	if _, err := s.GetItemSummary(itemID, "openai-compatible", "m2", 1, "en"); err != nil {
		t.Fatal("prune removed the current row")
	}
}

func TestItemSummaryCascadeDelete(t *testing.T) {
	s := NewInMemoryForTest(t)
	itemID := seedSummaryItem(t, s)
	if err := s.SaveItemSummary(ItemSummary{ItemID: itemID, Provider: "openai-compatible", Model: "m", PromptVersion: 1, Language: "en", Text: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM items WHERE id = ?`, itemID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetItemSummary(itemID, "openai-compatible", "m", 1, "en"); err != ErrItemSummaryNotFound {
		t.Fatalf("summary should cascade delete with its item: %v", err)
	}
}

// NewInMemoryForTest opens a migrated store on a temp file.
func NewInMemoryForTest(t *testing.T) *Store {
	t.Helper()
	st, err := NewWithPath(t.TempDir() + "/summary_test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}
