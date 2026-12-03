package main

import (
	"testing"

	"github.com/clip-rss/clip/api"
)

func TestApplicationMenuUsesNativeUpdateEntryInEveryLanguage(t *testing.T) {
	v, _ := actionFixture(t)
	called := false
	api.ConfigureSystemUpdates(v.services.Business.System, nil)
	v.services.Business.System.CheckUpdateFn = func() { called = true }
	for _, language := range []string{"zh", "zh-TW", "en"} {
		v.settings.Language = language
		menu := nativeApplicationMenu(v, &childWindows{view: v})
		check, about := menu.ItemByID("clip-update"), menu.ItemByID("clip-about")
		if check == nil || about == nil || check.Label != v.text("settings.about.checkUpdate") {
			t.Fatalf("missing native actions in %s", language)
		}
		check.Click(check, nil)
		if !called {
			t.Fatal("check bypassed native update platform")
		}
		called = false
	}
}
