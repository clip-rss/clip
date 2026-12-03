package main

import (
	"context"
	"strconv"
	"strings"

	"github.com/clip-rss/clip/api"
	"github.com/egoist/mygo/ui"
)

type remoteOPMLState struct {
	url, error string
	open, busy bool
	toast      messageToastState
}

func (v *runtimeView) openRemoteOPML() {
	if !v.remoteOPML.open {
		v.remoteOPML.open, v.remoteOPML.error = true, ""
	}
	if v.showRemoteOPMLWindow != nil {
		v.showRemoteOPMLWindow()
	}
}

func (v *runtimeView) closeRemoteOPML() {
	if v.remoteOPML.busy {
		if v.requests != nil {
			v.requests.CancelSettings()
		}
		v.remoteOPML.busy, v.settingsPage.busy, v.settingsPage.action = false, false, ""
		v.setSettingsMessage(feedbackMessage{key: "native.settingsCanceled"})
	}
	v.remoteOPML.open = false
	if v.closeRemoteOPMLWindow != nil {
		v.closeRemoteOPMLWindow()
	}
}

func (v *runtimeView) remoteOPMLFields(c *ui.Context) {
	s := &v.remoteOPML
	ui.Column(c.Key("remote-opml-fields")).FillWidth().Gap(8).Children(func() {
		ui.Text(c, v.text("settings.data.importUrlLabel")).FontWeight(500)
		ui.TextInput(c.Key("remote-opml-url"), &s.url).FillWidth().
			Label(v.text("settings.data.importUrlLabel")).Placeholder(v.text("settings.data.importUrlPlaceholder")).Disabled(s.busy)
		ui.Text(c, v.text("settings.data.importUrlDesc")).FillWidth().FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Padding(8, 0, 0).Children(func() {
			v.shellGlassButton(c, v.text("native.cancel")).OnClick(v.closeRemoteOPML)
			importButton := v.settingsActionButton(c, "settings.data.import", "settings.data.import").
				Background(ui.Transparent).Border(0, ui.Transparent).TextColor(c.Theme().AccentText).Material(v.tintedButtonMaterial(c.Theme().Accent))
			shellButtonMotion(importButton, shellPressScale).Disabled(s.busy || v.settingsPage.busy || v.importing || strings.TrimSpace(s.url) == "").OnClick(v.importRemoteOPML)
		})
	})
	s.toast.render(c, "remote-opml-feedback", s.error, "error", 0, 0)
	v.renderToastViewport(c)
}

func (v *runtimeView) importRemoteOPML() {
	s := &v.remoteOPML
	raw := strings.TrimSpace(s.url)
	if !s.open || s.busy || v.settingsPage.busy || v.importing || raw == "" || v.requests == nil {
		return
	}
	s.busy, s.error, v.settingsPage.busy = true, "", true
	v.settingsPage.action = "settings.data.import"
	v.setSettingsMessage(feedbackMessage{})
	service := v.services.Business.OPML
	v.requests.SettingsOperation(func(ctx context.Context) func() {
		result, err := api.ImportOPMLURLContext(ctx, service, raw)
		return func() {
			s.busy, v.settingsPage.busy, v.settingsPage.action = false, false, ""
			if err != nil {
				s.error = err.Error()
				return
			}
			v.setSettingsMessage(feedbackMessage{key: "native.importedFeeds", parameters: map[string]string{"count": strconv.Itoa(result.Feeds)}})
			v.reloadBusinessState()
			v.closeRemoteOPML()
		}
	})
}
