package main

import (
	"testing"
	"time"
)

func TestRelativeTimeMatchesReaderBoundaries(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.Local)
	for _, test := range []struct {
		elapsed time.Duration
		want    string
	}{
		{-time.Hour, "Just now"}, {59 * time.Second, "Just now"},
		{time.Minute, "1 min ago"}, {59 * time.Minute, "59 min ago"},
		{time.Hour, "1 hr ago"}, {23 * time.Hour, "23 hr ago"},
		{24 * time.Hour, "1 day ago"}, {48 * time.Hour, "2 days ago"},
		{30 * 24 * time.Hour, now.Add(-30 * 24 * time.Hour).Format("2006-01-02")},
	} {
		if got := relativeTime("en", now.Add(-test.elapsed), now); got != test.want {
			t.Fatalf("%s: got %q want %q", test.elapsed, got, test.want)
		}
	}
	for _, test := range []struct{ language, want string }{{"zh", "2 小时前"}, {"zh-TW", "2 小時前"}} {
		if got := relativeTime(test.language, now.Add(-2*time.Hour), now); got != test.want {
			t.Fatalf("%s: %q", test.language, got)
		}
	}
	if relativeTime("en", time.Time{}, now) != "Never" {
		t.Fatal("missing time should not display year 0001")
	}
}
