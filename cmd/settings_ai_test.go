package main

import (
	"testing"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/summary"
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

	// Clearing asks for inline confirmation, then removes the configuration.
	clickSettingsButton(t, tt, v.text("settings.ai.clear"))
	if v.settingsPage.confirmAction != "clear-ai" {
		t.Fatal("clear did not ask for confirmation")
	}
	tt.Frame()
	clickSettingsButton(t, tt, v.text("native.confirm"))
	if v.settingsPage.confirmAction != "" {
		t.Fatal("confirmation was not dismissed")
	}
	cfg, err = v.services.Business.Summary.GetSummaryConfig()
	if err != nil || cfg.BaseURL != "" || cfg.HasAPIKey {
		t.Fatalf("clear did not remove config: %+v err=%v", cfg, err)
	}
	if v.ai.configured {
		t.Fatal("clearing should disable the reader action")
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
