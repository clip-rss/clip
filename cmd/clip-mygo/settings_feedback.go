package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Remember dismissed results without suppressing the same result from a new action.
type messageToastState struct {
	message, kind string
	revision      uint64
}

func (state *messageToastState) render(c *ui.Context, id, message, kind string, revision uint64, timeout time.Duration) {
	next := messageToastState{message: message, kind: kind, revision: revision}
	if *state == next {
		return
	}
	*state = next
	if message == "" {
		c.CloseToast(id)
		return
	}
	c.AddToast(ui.Toast{ID: id, Title: message, Type: kind, Timeout: timeout})
}

func (v *runtimeView) setSettingsError(message string) {
	s := &v.settingsPage
	s.error, s.feedback = message, feedbackMessage{}
	s.feedbackRevision++
}

func (v *runtimeView) setSettingsMessage(message feedbackMessage) {
	s := &v.settingsPage
	s.error, s.feedback = "", message
	v.interactions.settingsError = ""
	s.feedbackRevision++
}

func (v *runtimeView) renderSettingsFeedback(c *ui.Context) {
	s := &v.settingsPage
	message, kind := s.feedback.text(v.settings.Language), "success"
	if s.error != "" {
		message, kind = s.error, "error"
	} else if message == "" && v.interactions.settingsError != "" {
		message, kind = v.interactions.settingsError, "error"
	} else if s.feedback.key == "native.settingsCanceled" {
		kind = "info"
	}
	s.toast.render(c, "settings-feedback", message, kind, s.feedbackRevision, 0)

	message = ""
	if s.tab == "backup" && s.backupStatus.LastError != "" && s.backupStatus.LastError != s.error {
		message = feedbackMessage{key: "settings.backup.opml.lastError", parameters: map[string]string{"message": s.backupStatus.LastError}}.text(v.settings.Language)
	}
	s.backupToast.render(c, "settings-backup-error", message, "error", 0, 0)
	v.renderToastViewport(c)
}
