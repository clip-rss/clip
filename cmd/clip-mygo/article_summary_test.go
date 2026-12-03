package main

import (
	"testing"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestArticleSummaryMatchesRetainedDOMText(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"empty", "", ""},
		{"plain", "  Plain\n\ttext  ", "Plain text"},
		{"markup", "<p>Hello <strong>世界</strong> &amp; RSS</p>", "Hello 世界 & RSS"},
		{"no invented block spaces", "<p>One</p><p>Two<br>Three</p>", "OneTwoThree"},
		{"entities", "&lt;b&gt;literal&lt;/b&gt;&nbsp;&#xFEFF; text", "<b>literal</b> text"},
		{"head excluded", "<html><head><title>Head</title></head><body>Body<!-- comment --></body></html>", "Body"},
		{"image only", `<p><img src="https://example.test/a" alt="not textContent"></p>`, ""},
		{"malformed", "<p>Broken <b>markup &amp; entities", "Broken markup & entities"},
		{"JS whitespace", "a\uFEFF\u00a0 b\u0085c", "a b\u0085c"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := articleSummaryText(tc.source); got != tc.want {
				t.Fatalf("summary=%q, want=%q", got, tc.want)
			}
		})
	}
}

func TestArticleSummaryDisplayDoesNotMutateStoredMarkup(t *testing.T) {
	v, _ := actionFixture(t)
	source := "<p>Visible &amp; <em>formatted</em> summary</p>"
	item := v.items[0]
	item.Summary = source
	if err := v.services.Store.UpdateItem(&item); err != nil {
		t.Fatal(err)
	}
	v.items = []store.Item{item}
	tt := ui.NewTester(v.articleList, 340, 600)
	if !tt.HasText("Visible & formatted summary") || tt.HasText("<p>") {
		t.Fatal("article displays raw summary markup")
	}
	if v.items[0].Summary != source {
		t.Fatal("display replaced source summary")
	}
	saved, err := v.services.Store.GetItem(item.ID)
	if err != nil || saved.Summary != source {
		t.Fatal("display changed persisted summary")
	}
}

func TestArticleBodySharesLeftEdgeAndKeepsMetadataInsideRow(t *testing.T) {
	for _, width := range []int{240, 340, 500} {
		v := &runtimeView{settings: store.Settings{Language: "en"}, items: []store.Item{{ID: 1, Title: "Aligned title", Summary: "A summary with enough words to wrap in a narrow article pane."}}}
		tt := ui.NewTester(v.articleList, width, 300)
		row, ok := tt.AccessByRole(ui.RoleButton, "Aligned title")
		if !ok || row.Bounds.H != 88 {
			t.Fatal("article row height changed")
		}
		summary, summaryOK := tt.Find(v.items[0].Summary)
		metadata, metadataOK := tt.Find(v.text("time.never"))
		if !summaryOK || !metadataOK {
			t.Fatal("article body content missing")
		}
		if summary.X != metadata.X || summary.X != row.Bounds.X+28 {
			t.Fatalf("body is not aligned beyond unread dot: summary=%+v meta=%+v", summary, metadata)
		}
		if metadata.Y+metadata.H > row.Bounds.Y+row.Bounds.H || summary.Y < row.Bounds.Y+26 {
			t.Fatalf("body overlaps or escapes row: summary=%+v meta=%+v", summary, metadata)
		}
		// Retained CSS: title 14*1.5, summary 12*1.4, metadata 12*1.5,
		// with two 2-DIP gaps. Allow subpixel rounding of shaped text boxes.
		if summary.Y < row.Bounds.Y+30 || summary.Y > row.Bounds.Y+32 || metadata.H < 17 || metadata.H > 19 || summary.H > 34 {
			t.Fatalf("retained line-height rhythm changed: summary=%+v meta=%+v", summary, metadata)
		}
	}
}

func TestLongArticleSourceLeavesTimeVisible(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, width := range []int{240, 340, 500} {
			source := "A very long source name that must be truncated independently of the timestamp"
			v := &runtimeView{settings: store.Settings{Language: language}, feeds: []store.Feed{{ID: 1, Title: source}}, items: []store.Item{{ID: 1, FeedID: 1, Title: "Metadata layout"}}}
			tt := ui.NewTester(v.articleList, width, 300)
			name, nameOK := tt.Find(source)
			stamp, stampOK := tt.Find(v.text("time.never"))
			if !nameOK || !stampOK || name.W <= 0 || name.W > 160 || stamp.W <= 0 || stamp.X+stamp.W > float32(width)-28 || stamp.X < name.X+name.W {
				t.Fatalf("%s/%d source hides time: source=%+v timestamp=%+v", language, width, name, stamp)
			}
		}
	}
}
