package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

type treeEditor struct {
	open               bool
	kind               string
	id, parent         int64
	name, failure      string
	url                string
	categoryID         int64
	ids                []int64
	interval, maxItems float64
	invalidNumbers     bool
	inlineStarted      bool
	restoreFocus       bool
}

func (v *runtimeView) editTree(kind string, id, parent int64) {
	edit := treeEditor{open: true, kind: kind, id: id, parent: parent}
	if kind == "new" {
		edit.name = v.text("sidebar.newFolder")
		if parent != 0 && v.state.CollapsedCategories != nil {
			v.state.CollapsedCategories[parent] = false
		}
	}
	if kind == "category" || kind == "deleteCategory" {
		for _, category := range v.categories {
			if category.ID == id {
				edit.name = category.Name
			}
		}
	} else if kind == "feed" || kind == "editFeed" || kind == "deleteFeed" || kind == "cleanFeed" || kind == "info" {
		for _, feed := range v.feeds {
			if feed.ID == id {
				edit.name = feed.Title
				edit.url = feed.URL
				if feed.CategoryID != nil {
					edit.categoryID = *feed.CategoryID
				}
				edit.interval, edit.maxItems = float64(feed.UpdateInterval), float64(feed.MaxItems)
			}
		}
	}
	v.treeEdit = edit
}

func (v *runtimeView) commitTreeEdit() {
	e := &v.treeEdit
	if (e.kind == "category" || e.kind == "feed" || e.kind == "editFeed" || e.kind == "new") && strings.TrimSpace(e.name) == "" {
		return
	}
	if e.kind == "editFeed" && (strings.TrimSpace(e.url) == "" || e.invalidNumbers) {
		return
	}
	var err error
	switch e.kind {
	case "cleanFeed":
		_, err = v.services.Business.Items.CleanReadByFeed(e.id)
	case "deleteFeeds":
		for len(e.ids) > 0 {
			id := e.ids[0]
			if deleteErr := v.services.Business.Feeds.DeleteFeed(id); deleteErr != nil {
				err = deleteErr
				break
			}
			e.ids = e.ids[1:]
			delete(v.selectedFeeds, id)
			if v.selected != nil && v.selected.FeedID == id {
				v.clearArticle()
			}
		}
		if v.requests != nil {
			v.requests.CancelSelection()
		}
		v.selectionLoading, v.fullLoading = false, false
	case "new":
		_, err = v.services.Business.Categories.AddCategory(e.name, e.parent)
	case "category":
		category, loadErr := v.services.Store.GetCategory(e.id)
		if loadErr != nil {
			err = loadErr
		} else {
			category.Name = strings.TrimSpace(e.name)
			err = v.services.Business.Categories.UpdateCategory(*category)
		}
	case "feed", "editFeed":
		feed, loadErr := v.services.Business.Feeds.GetFeed(e.id)
		if loadErr != nil {
			err = loadErr
		} else {
			feed.Title = strings.TrimSpace(e.name)
			if e.kind == "editFeed" {
				feed.URL = strings.TrimSpace(e.url)
				feed.CategoryID = nil
				if e.categoryID != 0 {
					categoryID := e.categoryID
					feed.CategoryID = &categoryID
				}
				feed.UpdateInterval, feed.MaxItems = int(e.interval), int(e.maxItems)
			}
			err = v.services.Business.Feeds.UpdateFeed(*feed)
		}
	case "deleteFeed":
		err = v.services.Business.Feeds.DeleteFeed(e.id)
		if err == nil {
			if v.requests != nil {
				v.requests.CancelSelection()
			}
			v.selectionLoading, v.fullLoading = false, false
			if v.feedID == e.id {
				v.feedID = 0
			}
			if v.selected != nil && v.selected.FeedID == e.id {
				v.clearArticle()
			}
		}
	case "deleteCategory":
		descendants := v.categoryDescendants(e.id)
		err = v.services.Business.Categories.DeleteCategory(e.id)
		if err == nil && descendants[v.categoryID] {
			v.categoryID = 0
		}
	}
	if err != nil {
		e.failure = err.Error()
		if e.kind == "deleteFeeds" {
			v.reloadBusinessState()
		}
		return
	}
	e.open = false
	v.reloadBusinessState()
}

func (v *runtimeView) moveFeed(id, categoryID int64) {
	if err := v.services.Business.Categories.MoveToCategory(id, categoryID); err != nil {
		v.status = err.Error()
		return
	}
	v.reloadBusinessState()
}

func (v *runtimeView) pauseFeed(id int64, pause bool) {
	var err error
	if pause {
		err = v.services.Business.Feeds.PauseFeed(id)
	} else {
		err = v.services.Business.Feeds.ResumeFeed(id)
	}
	if err != nil {
		v.status = err.Error()
		return
	}
	v.reloadBusinessState()
}

func (v *runtimeView) clearArticle() {
	v.releaseReaderMedia()
	if v.requests != nil {
		v.requests.CancelSelection()
		v.requests.CancelNote()
	}
	v.selected, v.note = nil, ""
	v.reader = readerDocument{}
	v.resetAISummary()
	v.showSummary, v.noteOpen, v.typographyOpen = false, false, false
	v.selectionLoading, v.fullLoading, v.interactions.focusMode = false, false, false
}

func (v *runtimeView) treeEditorDialog(c *ui.Context) {
	e := &v.treeEdit
	if e.kind == "new" || e.kind == "category" || e.kind == "feed" {
		return
	}
	if e.kind == "editFeed" {
		v.editFeedDialog(c)
		return
	}
	if e.kind == "info" {
		v.feedInfoDialog(c)
		return
	}
	if e.kind == "deleteFeed" || e.kind == "deleteCategory" || e.kind == "deleteFeeds" || e.kind == "cleanFeed" {
		v.treeConfirmDialog(c)
		return
	}
}
