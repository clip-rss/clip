package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/summary"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestSettingsAITabSavesConfigAndKeepsStoredKey covers the settings loop:
// typing an endpoint/model persists them, a blank key preserves the stored
// ciphertext, the language choice shows friendly labels, and clearing removes
// the configuration after the inline confirmation.
func TestSettingsAITabSavesConfigAndKeepsStoredKey(t *testing.T) {
	v, _ := actionFixture(t)
	v.settingsPage.tab = "ai"
	tt := ui.NewTester(v.nativeSettingsFields, 900, 1000)

	host, ok := tt.AccessByRole(ui.RoleTextField, v.text("settings.ai.baseURL"))
	if !ok {
		t.Fatal("AI tab has no base URL field")
	}
	tt.ClickAt(host.Bounds.X+host.Bounds.W/2, host.Bounds.Y+host.Bounds.H/2)
	tt.Type("https://api.deepseek.com/v1")
	tt.Key(0, ui.KeyTab)
	tt.Type("deepseek-chat")
	tt.Key(0, ui.KeyTab)
	tt.Type("sk-test-key")

	clickSettingsButton(t, tt, v.text("settings.ai.save"))
	if v.settingsPage.error != "" {
		t.Fatalf("save failed: %s", v.settingsPage.error)
	}
	cfg, err := v.services.Business.Summary.GetSummaryConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://api.deepseek.com/v1" || cfg.Model != "deepseek-chat" || !cfg.HasAPIKey {
		t.Fatalf("config not saved: %+v", cfg)
	}
	if v.settingsPage.ai.APIKey != "" || !v.settingsPage.aiHasKey {
		t.Fatal("plaintext key should be cleared from the form after saving")
	}
	if !v.ai.configured {
		t.Fatal("saving should mark the reader action as configured")
	}

	// Changing only the model keeps the stored key.
	tt.Frame()
	model, _ := tt.AccessByRole(ui.RoleTextField, v.text("settings.ai.model"))
	tt.ClickAt(model.Bounds.X+model.Bounds.W/2, model.Bounds.Y+model.Bounds.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("deepseek-reasoner")
	clickSettingsButton(t, tt, v.text("settings.ai.save"))
	cfg, _ = v.services.Business.Summary.GetSummaryConfig()
	if cfg.Model != "deepseek-reasoner" || !cfg.HasAPIKey {
		t.Fatalf("blank key should keep the ciphertext: %+v", cfg)
	}

	// Clearing asks through the native message dialog, then removes the configuration.
	var dialog mygo.MessageOptions
	dialogCalls := 0
	v.showSettingsMessage = func(options mygo.MessageOptions) (mygo.MessageResult, error) {
		dialogCalls++
		dialog = options
		return mygo.MessageResult{Button: 1}, nil
	}
	clickSettingsButton(t, tt, v.text("settings.ai.clear"))
	if dialogCalls != 1 || dialog.Type != mygo.MessageWarning || dialog.Title != v.text("settings.ai.clear") || dialog.Message != v.text("settings.ai.clearDesc") {
		t.Fatalf("clear did not use the native warning dialog: %+v", dialog)
	}
	if !slices.Equal(dialog.Buttons, []string{v.text("native.cancel"), v.text("settings.ai.clearConfirm")}) || !slices.Equal(dialog.DestructiveButtons, []int{1}) {
		t.Fatalf("clear dialog buttons are incorrect: %+v", dialog)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, v.text("native.confirm")); ok {
		t.Fatal("clear action still rendered an inline confirmation")
	}
	cfg, err = v.services.Business.Summary.GetSummaryConfig()
	if err != nil || cfg.BaseURL != "" || cfg.HasAPIKey {
		t.Fatalf("clear did not remove config: %+v err=%v", cfg, err)
	}
	if v.ai.configured {
		t.Fatal("clearing should disable the reader action")
	}
}

func TestSettingsAIClearDialogCancelAndError(t *testing.T) {
	for _, test := range []struct {
		name   string
		button int
		err    error
	}{
		{name: "cancel", button: 0},
		{name: "dialog-error", button: 1, err: errors.New("message dialog unavailable")},
	} {
		t.Run(test.name, func(t *testing.T) {
			v, _ := actionFixture(t)
			v.settingsPage.tab = "ai"
			if err := v.services.Business.Summary.SaveSummaryConfig(api.SummaryConfigInput{
				BaseURL: "https://api.deepseek.com/v1", Model: "m", APIKey: "sk-test",
			}); err != nil {
				t.Fatal(err)
			}
			v.initializeSettingsPage()
			calls := 0
			v.showSettingsMessage = func(mygo.MessageOptions) (mygo.MessageResult, error) {
				calls++
				if cfg, err := v.services.Business.Summary.GetSummaryConfig(); err != nil || cfg.BaseURL == "" || !cfg.HasAPIKey {
					t.Fatal("configuration changed before dialog confirmation")
				}
				return mygo.MessageResult{Button: test.button}, test.err
			}
			tt := ui.NewTester(v.nativeSettingsFields, 900, 1000)
			clickSettingsButton(t, tt, v.text("settings.ai.clear"))
			tt.Frame()
			if calls != 1 {
				t.Fatal("clear did not open the native dialog")
			}
			cfg, err := v.services.Business.Summary.GetSummaryConfig()
			if err != nil || cfg.BaseURL == "" || !cfg.HasAPIKey || v.settingsPage.ai.BaseURL == "" || !v.settingsPage.aiHasKey || v.settingsPage.busy || v.settingsPage.feedback.key != "" {
				t.Fatal("cancel or dialog error changed the configuration or state")
			}
			if test.err != nil {
				if v.settingsPage.error != test.err.Error() {
					t.Fatal("dialog error was not reported")
				}
				if _, ok := tt.AccessByRole(ui.RoleAlert, test.err.Error()); !ok {
					t.Fatal("dialog error did not produce a toast")
				}
			} else if v.settingsPage.error != "" {
				t.Fatal("canceling the dialog produced an error")
			}
		})
	}
}

// TestSettingsAIMaxCharsZeroMeansUnlimited covers the "0 = no cap" rule: the
// field shows 0 for a stored unlimited config, the description explains it,
// stepping up from 0 lands on the minimum cap, and typing 0 back sticks.
func TestSettingsAIMaxCharsZeroMeansUnlimited(t *testing.T) {
	v, _ := actionFixture(t)
	if err := v.services.Business.Summary.SaveSummaryConfig(api.SummaryConfigInput{
		BaseURL: "https://api.deepseek.com/v1", Model: "m", MaxChars: 0,
	}); err != nil {
		t.Fatal(err)
	}
	v.settingsPage.tab = "ai"
	tt := ui.NewTester(v.nativeSettingsFields, 900, 1000)

	field, ok := tt.AccessByRole(ui.RoleTextField, v.text("settings.ai.maxChars"))
	if !ok {
		t.Fatal("max chars field missing")
	}
	if field.Value != "0" {
		t.Fatalf("unlimited config shown as %q, want 0", field.Value)
	}
	if !tt.HasText(v.text("settings.ai.maxCharsDesc")) {
		t.Fatal("description does not explain the zero limit")
	}

	if err := tt.Click(v.text("native.increase")); err != nil {
		t.Fatal(err)
	}
	if v.settingsPage.ai.MaxChars != summary.MinMaxChars {
		t.Fatalf("step up from 0 gave %d, want the minimum %d", v.settingsPage.ai.MaxChars, summary.MinMaxChars)
	}

	field, ok = tt.AccessByRole(ui.RoleTextField, v.text("settings.ai.maxChars"))
	if !ok {
		t.Fatal("max chars field missing after step")
	}
	tt.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("0")
	if v.settingsPage.ai.MaxChars != 0 {
		t.Fatalf("typing 0 gave %d, want unlimited", v.settingsPage.ai.MaxChars)
	}
}

func TestSettingsAILanguageChoiceUsesFriendlyLabels(t *testing.T) {
	v, _ := actionFixture(t)
	v.settingsPage.tab = "ai"
	v.settingsPage.ai.Language = "follow"
	tt := ui.NewTester(v.nativeSettingsFields, 900, 1000)
	button, ok := tt.AccessByRole(ui.RoleMenuButton, v.text("settings.ai.language"))
	if !ok {
		t.Fatal("language choice missing")
	}
	// The trigger shows the friendly label, not the raw stored token; mygo puts
	// a menu button's current selection in its description.
	if button.Description != v.text("settings.ai.languageFollow") {
		t.Fatalf("selected label = %q, want %q", button.Description, v.text("settings.ai.languageFollow"))
	}
	if !tt.HasText(v.text("settings.ai.languageFollow")) {
		t.Fatal("follow option did not use its translated label")
	}
	language := v.text("settings.ai.languageFollow")
	if language != "follow" && tt.HasText("follow") {
		t.Fatal("raw follow token leaked into the settings label")
	}
}
