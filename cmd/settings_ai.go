package main

import (
	"context"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/summary"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// settingsAI renders the AI Summary settings tab: endpoint, model, key, output
// language, input cap, a connection test and save/clear actions.
func (v *runtimeView) settingsAI(c *ui.Context) {
	s := &v.settingsPage
	if s.ai.Language == "" {
		s.ai.Language = summary.Follow
	}
	// MaxChars 为 0 表示不限制输入长度，是合法值，不能在这里回退成默认值。
	ui.Text(c, v.text("settings.ai.title")).FontSize(18).Bold()
	rows := []func(*ui.Context){
		func(c *ui.Context) {
			v.settingsItem(c, "settings.ai.baseURL", "settings.ai.baseURLDesc", func(c *ui.Context) {
				ui.TextInput(c.Key("ai-base-url"), &s.ai.BaseURL).FillWidth().Label(v.text("settings.ai.baseURL")).Placeholder("https://api.deepseek.com/v1").Disabled(s.busy)
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.ai.model", "settings.ai.modelDesc", func(c *ui.Context) {
				ui.TextInput(c.Key("ai-model"), &s.ai.Model).FillWidth().Label(v.text("settings.ai.model")).Placeholder("deepseek-chat").Disabled(s.busy)
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.ai.apiKey", "settings.ai.apiKeyDesc", func(c *ui.Context) {
				input := ui.TextInput(c.Key("ai-api-key"), &s.ai.APIKey).FillWidth().Label(v.text("settings.ai.apiKey")).Disabled(s.busy)
				input.Password()
				if s.aiHasKey {
					input.Placeholder(v.text("settings.ai.apiKeyKeep"))
				}
			})
		},
		func(c *ui.Context) {
			v.settingsChoice(c, "settings.ai.language", "settings.ai.languageDesc", s.ai.Language,
				[]string{summary.Follow, "zh-CN", "zh-TW", "en"}, "", func(value string) { s.ai.Language = value })
		},
		func(c *ui.Context) {
			maxChars := float64(s.ai.MaxChars)
			v.settingsItem(c, "settings.ai.maxChars", "settings.ai.maxCharsDesc", func(c *ui.Context) {
				v.settingsNumberStepper(c, "ai-max-chars", &maxChars, 0, summary.DefaultMaxChars,
					v.text("settings.ai.maxChars"), v.text("native.decrease"), v.text("native.increase"), s.busy,
					func() {
						// 0 表示不限制；正的中间值按保存规则就近规整（如 1 → 1000）。
						normalized := summary.ClampMaxChars(int(maxChars))
						maxChars = float64(normalized)
						s.ai.MaxChars = normalized
					})
			})
		},
		func(c *ui.Context) {
			ui.Row(c.Key("ai-actions")).FillWidth().Gap(8).Children(func() {
				v.settingsActionButton(c, "settings.ai.test", "settings.ai.test").Disabled(s.busy).OnClick(func() {
					cfg, service := s.ai, v.services.Business.Summary
					v.settingsOperation("settings.ai.test", func(ctx context.Context) (feedbackMessage, error) {
						return feedbackMessage{key: "settings.ai.testSuccess"}, api.TestSummaryConfigContext(ctx, service, cfg)
					}, nil)
				})
				v.settingsAccentButton(c, v.text("settings.ai.save")).Disabled(s.busy).OnClick(func() {
					if err := v.services.Business.Summary.SaveSummaryConfig(s.ai); err != nil {
						v.setSettingsError(err.Error())
						return
					}
					if cfg, err := v.services.Business.Summary.GetSummaryConfig(); err == nil {
						s.ai.APIKey, s.aiHasKey = "", cfg.HasAPIKey
					}
					v.refreshSummaryConfig()
					v.setSettingsMessage(feedbackMessage{key: "settings.ai.saved"})
				})
				v.settingsDangerButton(c, v.text("settings.ai.clear")).Disabled(s.busy || v.showSettingsMessage == nil).OnClick(v.confirmClearAI)
			})
		},
		func(c *ui.Context) {
			ui.Text(c, v.text("settings.ai.privacy")).Wrap().FontSize(12).LineHeight(1.5).TextColor(c.Theme().TextMuted)
		},
	}
	settingsRows(c, rows...)
}

// confirmClearAI asks through the native message dialog before deleting the AI
// summary endpoint, model and API key; the explanation that used to sit under
// the clear button lives in the dialog.
func (v *runtimeView) confirmClearAI() {
	s := &v.settingsPage
	if s.busy || v.showSettingsMessage == nil {
		return
	}
	options := mygo.MessageOptions{
		Type:          mygo.MessageWarning,
		Title:         v.text("settings.ai.clear"),
		Message:       v.text("settings.ai.clearDesc"),
		Buttons:       []string{v.text("native.cancel"), v.text("settings.ai.clearConfirm")},
		DefaultButton: 0, CancelButton: 0,
		DestructiveButtons: []int{1},
	}
	result, err := v.showSettingsMessage(options)
	if err != nil {
		v.setSettingsError(err.Error())
		return
	}
	if result.Button != 1 {
		return
	}
	if err := v.services.Business.Summary.ClearSummaryConfig(); err != nil {
		v.setSettingsError(err.Error())
		return
	}
	s.ai, s.aiHasKey = api.SummaryConfigInput{Language: summary.Follow, MaxChars: summary.DefaultMaxChars}, false
	v.refreshSummaryConfig()
	v.setSettingsMessage(feedbackMessage{key: "settings.ai.cleared"})
}
