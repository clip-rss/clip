package main

import (
	"testing"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestReaderSettingsPersistAndKeepFocusPreferencesSeparate(t *testing.T) {
	v, next := actionFixture(t)
	if err := v.services.Store.UpdateSettings(v.settings); err != nil {
		t.Fatal(err)
	}
	v.selectArticle(v.items[0].ID)
	next()
	v.readerFonts = []readerFont{{id: "installed-font", family: "Segoe UI"}}
	fontWindows := 0
	v.showFontWindow = func() { fontWindows++ }
	tt := ui.NewTester(func(c *ui.Context) { v.shell(c, func() {}) }, 1200, 800)
	if err := tt.Click(v.text("reader.settings.title")); err != nil {
		t.Fatal(err)
	}
	if tt.HasText(v.text("reader.background.sepia")) {
		t.Fatal("removed background is still offered in reading popover")
	}
	if err := tt.Click(v.text("reader.settings.fontSize") + " +"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.text("reader.settings.chooseFont")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.text("reader.font.serif")); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"reader.lineHeight.compact", "reader.width.wide", "reader.background.dark"} {
		if err := tt.Click(v.text(key)); err != nil {
			t.Fatal(err)
		}
		if selected, ok := tt.AccessByRole(ui.RoleRadio, v.text(key)); !ok || !selected.Checked {
			t.Fatalf("segment selection is not exposed: %s", key)
		}
	}
	saved, err := v.services.Store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if saved.ReaderFontSize != 17 || saved.FocusFontSize != 16 || saved.ReaderFontFamily != "serif" || saved.FocusFontFamily != "sans" || saved.ReaderLineHeight != 1.5 || saved.FocusLineHeight != 1.8 || saved.ReaderWidth != "800" || saved.FocusWidth != "800" || saved.ReaderBackground != "dark" || saved.FocusBackground != "default" {
		t.Fatalf("reader/focus settings=%+v", saved)
	}
	tt.Key(0, ui.KeyEscape)
	v.interactions.focusMode = true
	tt.Frame()
	if err := tt.Click(v.text("reader.settings.title")); err != nil {
		t.Fatal(err)
	}
	if tt.HasText(v.text("reader.background.sepia")) {
		t.Fatal("removed background is still offered in focus popover")
	}
	if err := tt.Click(v.text("reader.settings.fontSize") + " +"); err != nil {
		t.Fatal(err)
	}
	if selected, ok := tt.AccessByRole(ui.RoleRadio, v.text("reader.width.wide")); !ok || !selected.Checked {
		t.Fatal("focus mode should show its default width in the reading settings")
	}
	for _, option := range []struct {
		key, value string
		width      float32
	}{{"reader.width.narrow", "640", 640}, {"reader.width.wide", "800", 800}, {"reader.width.full", "full", 100000}} {
		if err := tt.Click(v.text(option.key)); err != nil {
			t.Fatal(err)
		}
		saved, err := v.services.Store.GetSettings()
		_, _, width, _ := v.readerTypography()
		if err != nil || saved.FocusWidth != option.value || saved.ReaderWidth != "800" || width != option.width {
			t.Fatalf("focus width did not apply independently: %+v width=%v err=%v", saved, width, err)
		}
	}
	if err := tt.Click(v.text("reader.settings.chooseFont")); err != nil {
		t.Fatal(err)
	}
	if selected, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, v.text("reader.font.sans")); !ok || !selected.Checked {
		t.Fatal("font menu does not show the active focus font")
	}
	if err := tt.Click("installed-font"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.text("reader.lineHeight.loose")); err != nil {
		t.Fatal(err)
	}
	// Arrow keys must update the segmented value through the same save path.
	tt.Key(0, ui.KeyLeft)
	if selected, ok := tt.AccessByRole(ui.RoleRadio, v.text("reader.lineHeight.moderate")); !ok || !selected.Checked {
		t.Fatal("keyboard did not update the line height segment")
	}
	if err := tt.Click(v.text("reader.background.light")); err != nil {
		t.Fatal(err)
	}
	saved, err = v.services.Store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if saved.ReaderFontSize != 17 || saved.FocusFontSize != 17 || saved.ReaderFontFamily != "serif" || saved.FocusFontFamily != "installed-font" || saved.ReaderLineHeight != 1.5 || saved.FocusLineHeight != 1.8 || saved.ReaderWidth != "800" || saved.FocusWidth != "full" || saved.ReaderBackground != "dark" || saved.FocusBackground != "light" {
		t.Fatal("focus preference overwrote reader preference")
	}
	tt.Key(0, ui.KeyEscape)
	if v.typographyOpen || !v.interactions.focusMode {
		t.Fatal("Escape closed both reading settings and focus mode")
	}
	if err := tt.Click(v.text("reader.settings.title")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.text("reader.settings.chooseFont")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.text("reader.settings.fontNew")); err != nil {
		t.Fatal(err)
	}
	if fontWindows != 1 || v.typographyOpen {
		t.Fatal("more fonts did not close reading settings and open the font library")
	}
	before := v.settings
	if err := v.services.Store.Close(); err != nil {
		t.Fatal(err)
	}
	v.changeReaderSettings(func(s *store.Settings) { s.FocusFontSize = 18 })
	if v.settings != before || v.interactions.settingsError == "" {
		t.Fatal("failed save changed live preferences or hid error")
	}
}

func TestFocusWidthSettingsMenuPersistsIndependently(t *testing.T) {
	v, _ := actionFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { v.settingsReading(c, true) }, 640, 600)
	control, ok := tt.AccessByRole(ui.RoleMenuButton, v.text("reader.settings.width"))
	if !ok {
		t.Fatal("focus width is missing from the settings window")
	}
	tt.ClickAt(control.Bounds.X+control.Bounds.W/2, control.Bounds.Y+control.Bounds.H/2)
	if err := tt.ChooseMenuItem(v.text("native.readerWidth.full")); err != nil {
		t.Fatal(err)
	}
	saved, err := v.services.Store.GetSettings()
	if err != nil || saved.FocusWidth != "full" || saved.ReaderWidth != "640" || !v.readerReflow {
		t.Fatalf("settings window did not preserve independent reading widths: %+v err=%v", saved, err)
	}
}
