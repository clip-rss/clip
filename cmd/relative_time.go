package main

import (
	"strconv"
	"time"

	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
)

// Match the retained frontend's Time.ts boundaries and shared translations.
func relativeTime(language string, published, now time.Time) string {
	if published.IsZero() {
		return i18n.Text(language, "time.never", nil)
	}
	elapsed := now.Sub(published)
	if elapsed < time.Minute {
		return i18n.Text(language, "time.justNow", nil)
	}
	key, count := "time.minutesAgo", int(elapsed/time.Minute)
	switch {
	case elapsed >= 30*24*time.Hour:
		return published.Local().Format("2006-01-02")
	case elapsed >= 24*time.Hour:
		key, count = "time.daysAgo", int(elapsed/(24*time.Hour))
		if count != 1 && i18n.Language(language) == "en" {
			key += "_plural"
		}
	case elapsed >= time.Hour:
		key, count = "time.hoursAgo", int(elapsed/time.Hour)
	}
	return i18n.Text(language, key, map[string]string{"count": strconv.Itoa(count)})
}
