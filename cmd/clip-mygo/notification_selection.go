package main

import (
	"strconv"
	"strings"
)

func notificationArticleID(id string) (int64, bool) {
	if !strings.HasPrefix(id, "article:") {
		return 0, false
	}
	value, err := strconv.ParseInt(strings.TrimPrefix(id, "article:"), 10, 64)
	return value, err == nil && value > 0
}

// Notification selection first opens a neutral scope so the target can be
// read independently of the user's previous search, category and filters.
func (v *runtimeView) locateNotification(id int64) {
	if v.requests == nil {
		v.pendingArticle = id
		return
	}
	if err := v.flushNote(); err != nil {
		v.status = err.Error()
		return
	}
	v.pendingArticle = 0
	v.feedID, v.categoryID, v.query, v.interactions.filter = 0, 0, "", "all"
	v.status = ""
	v.requests.CancelSearch()
	v.loadItems(false)
	v.selectArticle(id)
}
