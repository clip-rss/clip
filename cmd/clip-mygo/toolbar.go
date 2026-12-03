package main

import (
	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"github.com/clip-rss/clip/internal/logging"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// shellToolbarHeight is the height of each column's own toolbar. It matches
// the hidden title bar so every column's top row clears the native window
// controls and offers the same drag strip.
const shellToolbarHeight float32 = 56

func (v *runtimeView) updateAppearance(change func(*store.Settings)) {
	// Re-read to preserve concurrent settings changes made by other services.
	settings, err := v.services.Business.Settings.GetSettings()
	if err == nil {
		change(&settings)
		settings = normalizeAppearanceSettings(settings)
		err = v.services.Business.Settings.UpdateSettings(settings)
	}
	if err != nil {
		v.status = err.Error()
		v.interactions.settingsError = err.Error()
		v.setSettingsError(err.Error())
		return
	}
	if v.status == v.interactions.settingsError {
		v.status = ""
	}
	v.interactions.settingsError = ""
	v.setSettingsMessage(feedbackMessage{})
	v.settings = settings
	logging.Printf("settings", "settings saved")
	if v.appearanceChanged != nil {
		v.appearanceChanged()
	}
}

func (v *runtimeView) configureAppearance() mygo.ThemeSource {
	source := mygo.ThemeLight
	switch v.settings.Theme {
	case "dark":
		source = mygo.ThemeDark
	case "system":
		source = mygo.ThemeSystem
	}
	mygo.Theme.SetSource(source)
	v.configureLocale()
	return source
}

func (v *runtimeView) configureLocale() {
	i18n.RegisterNativeCatalog()
	// Keep the Chinese region when matching the shared catalog's "zh" ID:
	// DirectWrite falls back to Japanese and Traditional Chinese fonts for "zh".
	mygo.App.SetLanguages("en", "zh-CN", "zh-TW")
	mygo.App.SetLocale(i18n.Locale(v.settings.Language))
}

func (v *runtimeView) applyAppearance(window *mygo.Window) {
	source := v.configureAppearance()
	window.SetWindowButtonsTheme(source)
	theme := v.shellTheme(v.settings.Theme, mygo.Theme.IsDark())
	_ = window.SetBackgroundColor(colorHex(theme.Background))
}

func (v *runtimeView) shell(c *ui.Context, refresh func()) {
	// Each column draws its own toolbar; the shell only provides the durable
	// focus target and the window-level overlays (dialogs and shortcuts).
	// A blank press needs that target: otherwise removing a popover restores
	// its opener when the framework sees no focus.
	ui.Column(c.Key("shell")).Fill().TabStop(false).Children(func() {
		v.shellOverlays(c, refresh)
		v.render(c)
	})
}

func (v *runtimeView) shellOverlays(c *ui.Context, refresh func()) {
	// Programmatic blur after Escape or a history selection needs a real node,
	// separate from DragWindow, which must not be focusable.
	ui.Box(c.Key("toolbar-focus-rest")).Size(0, 0).TabStop(false).Bind(&v.interactions.toolbarRest)
	v.routeShortcuts(c, refresh)
	v.settingsDialog(c)
	v.addFeedDialog(c)
	v.treeEditorDialog(c)
}

func (v *runtimeView) toggleSidebar() {
	v.state.SidebarCollapsed = !v.state.SidebarCollapsed
	if v.services != nil {
		if err := v.services.SaveUIState(v.state); err != nil {
			v.status = err.Error()
		}
	}
}

// columnToolbarInsets returns the native window-control room a column's
// toolbar must leave, as (right, left). The sidebar is leftmost whenever it is
// shown; the list takes the native controls on the left while the sidebar is
// collapsed; the reader is always the rightmost column.
func (v *runtimeView) columnToolbarInsets(c *ui.Context, column string) (right, left float32) {
	bar := c.TitleBar()
	switch column {
	case "sidebar":
		left = bar.Left
	case "list":
		if v.state.SidebarCollapsed {
			left = bar.Left
		}
	case "reader":
		right = bar.Right
		if v.interactions.focusMode {
			left = bar.Left
		}
	}
	return
}
