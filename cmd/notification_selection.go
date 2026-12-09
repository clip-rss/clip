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

// Notification selection resolves the notification's article to its feed and
// opens a neutral scope for that feed. The reader stays closed: a click only
// activates the window and selects the source that produced the notification.
func (v *runtimeView) locateNotification(id int64) {
	if v.requests == nil {
		v.pendingArticle = id
		return
	}
	item, err := v.services.Business.Items.GetItem(id)
	if err != nil || item == nil {
		v.pendingArticle = 0
		v.status = v.text("article.empty.notificationMissing")
		return
	}
	v.pendingArticle = 0
	v.status = ""
	v.interactions.filter = "all"
	v.revealFeedScope(item.FeedID)
	v.selectScope(item.FeedID, 0)
}

// revealFeedScope expands collapsed ancestors so the selected feed's row is
// visible in the sidebar tree.
func (v *runtimeView) revealFeedScope(feedID int64) {
	var categoryID *int64
	for _, feed := range v.feeds {
		if feed.ID == feedID {
			categoryID = feed.CategoryID
			break
		}
	}
	if categoryID == nil {
		return
	}
	parents := make(map[int64]*int64, len(v.categories))
	for _, category := range v.categories {
		parents[category.ID] = category.ParentID
	}
	if v.state.CollapsedCategories == nil {
		v.state.CollapsedCategories = map[int64]bool{}
	}
	changed := false
	seen := map[int64]bool{}
	for id := *categoryID; !seen[id]; {
		seen[id] = true
		parent, valid := parents[id]
		if !valid {
			break
		}
		if v.state.CollapsedCategories[id] {
			v.state.CollapsedCategories[id] = false
			changed = true
		}
		if parent == nil {
			break
		}
		id = *parent
	}
	if !changed {
		return
	}
	if err := v.services.SaveUIState(v.state); err != nil {
		v.status = err.Error()
	}
}
