package main

import (
	"strconv"

	"github.com/clip-rss/clip/api"
)

func (v *runtimeView) importOPML() {
	if v.importing || v.importSource == nil {
		return
	}
	path, err := v.importSource(v.settings.Language)
	if err != nil {
		v.status = err.Error()
		v.setSettingsError(err.Error())
		return
	}
	if path == "" {
		return
	}
	v.importing = true
	v.status, v.feedback = "", feedbackMessage{}
	v.setSettingsMessage(feedbackMessage{})
	v.requests.ImportOPMLFile(path, func(result api.ImportResult, err error) {
		v.importing = false
		if err != nil {
			v.status = err.Error()
			v.setSettingsError(err.Error())
			return
		}
		v.feeds, err = v.services.Business.Feeds.ListFeeds()
		if err != nil {
			v.status = err.Error()
			v.setSettingsError(err.Error())
			return
		}
		v.categories, err = v.services.Business.Categories.ListCategories()
		if err != nil {
			v.status = err.Error()
			v.setSettingsError(err.Error())
			return
		}
		v.reloadCounts()
		v.showMessage("settings.data.importSuccess", map[string]string{"feeds": strconv.Itoa(result.Feeds), "skipped": strconv.Itoa(result.Skipped), "categories": strconv.Itoa(result.Categories)})
		v.setSettingsMessage(v.feedback)
	})
}
