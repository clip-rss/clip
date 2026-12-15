package main

import (
	"errors"
	"time"

	"github.com/clip-rss/clip/internal/store"
)

func (v *runtimeView) selectArticle(id int64) {
	v.requests.CancelAutoRead()
	if err := v.flushNote(); err != nil {
		v.status = err.Error()
		return
	}
	v.selectionLoading, v.fullLoading = true, false
	v.releaseReaderMedia()
	v.requests.Select(id, func(selected *store.Item, err error) {
		v.selectionLoading = false
		if err != nil {
			if errors.Is(err, store.ErrItemNotFound) {
				v.clearArticle()
			}
			v.status = err.Error()
			return
		}
		if selected == nil {
			v.clearArticle()
			v.status = v.text("article.empty.noArticles")
			return
		}
		if err := v.flushNote(); err != nil {
			v.status = err.Error()
			return
		}
		v.trackAISelection(selected.ID)
		v.refreshSummaryConfig()
		v.selected, v.note = selected, selected.Note
		v.showSummary = false
		if !selected.IsRead && v.settings.AutoMarkReadDelay >= 0 {
			mark := func() {
				if v.selected != nil && v.selected.ID == id && !v.selected.IsRead {
					v.markArticle(id, true)
				}
			}
			if v.settings.AutoMarkReadDelay == 0 {
				mark()
			} else {
				v.requests.AfterAutoRead(time.Duration(v.settings.AutoMarkReadDelay)*time.Millisecond, mark)
			}
		}
	})
}
