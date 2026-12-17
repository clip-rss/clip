package main

import (
	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"github.com/egoist/mygo/ui"
)

// Message identity stays in the model so changing language translates an
// already displayed asynchronous result without repeating the request.
type feedbackMessage struct {
	key        string
	parameters map[string]string
}

func (message feedbackMessage) text(language string) string {
	if message.key == "" {
		return ""
	}
	return i18n.Text(language, message.key, message.parameters)
}

func (v *runtimeView) showMessage(key string, parameters map[string]string) {
	v.status = ""
	v.feedback = feedbackMessage{key: key, parameters: parameters}
}

func (v *runtimeView) statusText() string {
	if v.status != "" {
		return v.status
	}
	if v.feedback.key == "" {
		return ""
	}
	return i18n.Text(v.settings.Language, v.feedback.key, v.feedback.parameters)
}

// Feedback must not resize the panes or move rows underneath the pointer.
// Query counts already appear in the search header; announce them without
// creating a second, permanent status row in the application shell.
func (v *runtimeView) renderFeedback(c *ui.Context) {
	if v.showSettingsWindow == nil && v.interactions.settingsOpen {
		return // The fallback settings modal renders this window's viewport.
	}
	message := v.statusText()
	if message != v.displayedFeedback {
		v.displayedFeedback = message
		c.CloseToast("shell-feedback")
		if message != "" {
			if v.status == "" && v.feedback.key == "article.searchResult" {
				c.Announce(message)
			} else {
				kind := "info"
				if v.status != "" {
					kind = "error"
				}
				c.AddToast(ui.Toast{ID: "shell-feedback", Title: message, Type: kind})
			}
		}
	}
	v.renderToastViewport(c)
}

// Each native window owns a viewport; settings reuse the shell's toast style.
func (v *runtimeView) renderToastViewport(c *ui.Context) {
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		// Toasts sit below the per-column toolbars so they never cover the
		// sidebar or list controls they report about.
		viewport.Justify(ui.Start).AlignItems(ui.Center).Padding(shellToolbarHeight+8, 12, 12).Gap(8)
		width, _ := c.Size()
		for _, toast := range toasts {
			parts := ui.ToastBase(c, toast)
			theme := c.Theme()
			// Toasts keep the semantic palette and never the user's accent, so
			// changing the theme color cannot repaint results (e.g. a font
			// count) as an error or success.
			accent := theme.Text
			role := ui.RoleStatus
			switch toast.Type {
			case "error":
				accent, role = theme.Danger, ui.RoleAlert
			case "success":
				accent = theme.Success
			case "warning":
				accent = theme.Warning
			}
			// A soft drop shadow lifts the toast off the list/reader content it
			// floats over; the dark theme needs a heavier shadow to read.
			shadow := ui.RGBA(0, 0, 0, 0.16)
			if theme.Dark {
				shadow = ui.RGBA(0, 0, 0, 0.45)
			}
			parts.Root.Row().Width(min(480, width-24)).Padding(12, 14).Gap(8).Radius(8).
				Background(theme.Background.Mix(accent, 0.12)).Border(1, theme.Background.Mix(accent, 0.4)).
				Shadow(0, 4, 16, 0, shadow).
				Role(role).Label(toast.Title).Transition(shellFadeMotion()).Children(func() {
				ui.Text(c, toast.Title).Grow(1).MinWidth(0).Wrap().MaxLines(3).Tooltip(toast.Title).FontSize(13).LineHeight(1.5).TextColor(theme.Text)
				parts.CloseButton().Width(22).Height(22).Shrink(0).Label(v.text("reader.lightbox.close")).Children(func() {
					ui.Icon(c, clearIcon).Width(14).Height(14).TextColor(theme.TextMuted)
				})
			})
		}
	})
}
