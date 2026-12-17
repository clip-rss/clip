package main

import (
	"image"
	"math"
	"testing"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

// settingsGlassProbe names one control on a settings page by the label
// assistive technology reads, which is the translated text of an i18n key.
type settingsGlassProbe struct {
	role  ui.Role
	label string
}

// settingsGlassTester renders the whole settings window, left sidebar
// included, with the light theme so the pixels of each control can be
// compared across appearance modes.
func settingsGlassTester(v *runtimeView, reduce bool) *ui.Tester {
	theme := shellTheme("light", false)
	return ui.NewTesterWith(func(c *ui.Context) {
		c.SetTheme(&theme)
		ui.Box(c).Fill().Background(theme.Background).Children(func() { v.nativeSettingsFields(c) })
	}, 900, 1400, ui.TesterOptions{Preferences: ui.Preferences{ReduceTransparency: reduce, TextScale: 1}})
}

// assertSettingsGlassControl compares one control across the three modes: the
// glass page and the solid page must keep the control in place, the glass one
// must paint it differently from the solid one when wantsGlass is true and
// identically when it is false, and Reduce Transparency must always land on
// the solid pixels.
func assertSettingsGlassControl(t *testing.T, v *runtimeView, glass, solid, reduced *ui.Tester, probe settingsGlassProbe, wantsGlass bool) {
	t.Helper()
	label := v.text(probe.label)
	glassInfo, ok := glass.AccessByRole(probe.role, label)
	if !ok {
		t.Fatalf("%q is missing with glass on", label)
	}
	solidInfo, ok := solid.AccessByRole(probe.role, label)
	if !ok || solidInfo.Bounds != glassInfo.Bounds {
		t.Fatalf("%q moved with the material: glass=%+v solid=%+v", label, glassInfo.Bounds, solidInfo.Bounds)
	}
	reducedInfo, ok := reduced.AccessByRole(probe.role, label)
	if !ok || reducedInfo.Bounds != glassInfo.Bounds {
		t.Fatalf("%q moved with Reduce Transparency: reduced=%+v glass=%+v", label, reducedInfo.Bounds, glassInfo.Bounds)
	}
	region := image.Rect(int(math.Round(float64(glassInfo.Bounds.X))), int(math.Round(float64(glassInfo.Bounds.Y))),
		int(math.Round(float64(glassInfo.Bounds.X+glassInfo.Bounds.W))), int(math.Round(float64(glassInfo.Bounds.Y+glassInfo.Bounds.H))))
	if region.Empty() || !region.In(glass.Image().Bounds()) {
		t.Fatalf("%q is outside the window: %v", label, region)
	}
	if changed := toolbarBlurRegionChanged(glass.Image(), solid.Image(), region); changed != wantsGlass {
		t.Fatalf("%q glass=%v, want %v", label, changed, wantsGlass)
	}
	if toolbarBlurRegionChanged(reduced.Image(), solid.Image(), region) {
		t.Fatalf("%q ignored Reduce Transparency", label)
	}
}

// TestSettingsControlsAdoptGlass checks that every settings page draws its
// interactive controls in the appearance setting's material: menu buttons,
// buttons and number steppers change when glass is on, while switches, text
// fields and About's text links keep the theme's own paints.
func TestSettingsControlsAdoptGlass(t *testing.T) {
	pages := []struct {
		tab   string
		glass []settingsGlassProbe
		solid []settingsGlassProbe
	}{
		{
			tab: "general",
			glass: []settingsGlassProbe{
				{ui.RoleMenuButton, "settings.general.language"},
				{ui.RoleMenuButton, "settings.general.maxItems"},
			},
		},
		{
			tab:   "theme",
			glass: []settingsGlassProbe{{ui.RoleMenuButton, "settings.theme.theme"}},
		},
		{
			tab:   "notification",
			glass: []settingsGlassProbe{{ui.RoleMenuButton, "settings.notification.title"}},
		},
		{
			tab: "reading",
			glass: []settingsGlassProbe{
				{ui.RoleMenuButton, "reader.settings.font"},
				{ui.RoleMenuButton, "settings.reading.autoMarkRead"},
				{ui.RoleButton, "settings.fonts.title"},
			},
		},
		{
			tab: "proxy",
			glass: []settingsGlassProbe{
				{ui.RoleButton, "settings.proxy.testBtn"},
				{ui.RoleButton, "settings.proxy.save"},
			},
			solid: []settingsGlassProbe{{ui.RoleTextField, "settings.proxy.host"}},
		},
		{
			tab: "backup",
			glass: []settingsGlassProbe{
				{ui.RoleButton, "settings.backup.webdav.test"},
				{ui.RoleButton, "settings.backup.webdav.save"},
				{ui.RoleButton, "settings.backup.opml.save"},
				{ui.RoleButton, "native.increase"},
			},
			solid: []settingsGlassProbe{{ui.RoleTextField, "settings.backup.webdav.url"}},
		},
		{
			tab: "data",
			glass: []settingsGlassProbe{
				{ui.RoleMenuButton, "settings.data.import"},
				{ui.RoleButton, "settings.data.export"},
				{ui.RoleButton, "settings.log.openDir"},
			},
		},
		{
			tab: "ai",
			glass: []settingsGlassProbe{
				{ui.RoleMenuButton, "settings.ai.language"},
				{ui.RoleButton, "settings.ai.test"},
				{ui.RoleButton, "settings.ai.save"},
				{ui.RoleButton, "native.increase"},
			},
			solid: []settingsGlassProbe{{ui.RoleTextField, "settings.ai.baseURL"}},
		},
		{
			tab:   "about",
			glass: []settingsGlassProbe{{ui.RoleButton, "settings.about.checkUpdate"}},
			solid: []settingsGlassProbe{{ui.RoleButton, "settings.about.links.sourceCode"}},
		},
		{
			// The Liquid Glass switch is left out: its own checked state is
			// what turns the material on, so it cannot be compared across modes.
			tab: "accessibility",
			solid: []settingsGlassProbe{
				{ui.RoleSwitch, "settings.accessibility.reduceMotion"},
				{ui.RoleSwitch, "settings.accessibility.showFocusIndicator"},
			},
		},
	}
	for _, page := range pages {
		page := page
		t.Run(page.tab, func(t *testing.T) {
			v, _ := actionFixture(t)
			v.settings.Language, v.settings.Theme = "en", "light"
			v.settingsPage.tab = page.tab
			v.settings.LiquidGlass = true
			glass, reduced := settingsGlassTester(v, false), settingsGlassTester(v, true)
			v.settings.LiquidGlass = false
			solid := settingsGlassTester(v, false)
			for _, probe := range page.glass {
				assertSettingsGlassControl(t, v, glass, solid, reduced, probe, true)
			}
			for _, probe := range page.solid {
				assertSettingsGlassControl(t, v, glass, solid, reduced, probe, false)
			}
		})
	}
}

// TestSettingsInlineConfirmAdoptsGlass checks the clear-confirmation strip the
// AI Summary and backup pages draw inside the page: its buttons follow the
// appearance setting instead of always painting glass.
func TestSettingsInlineConfirmAdoptsGlass(t *testing.T) {
	v, _ := actionFixture(t)
	v.settings.Language, v.settings.Theme = "en", "light"
	v.settingsPage.tab, v.settingsPage.confirmAction = "ai", "clear-ai"
	v.settings.LiquidGlass = true
	glass, reduced := settingsGlassTester(v, false), settingsGlassTester(v, true)
	v.settings.LiquidGlass = false
	solid := settingsGlassTester(v, false)
	for _, probe := range []settingsGlassProbe{
		{ui.RoleButton, "native.cancel"},
		{ui.RoleButton, "native.confirm"},
	} {
		assertSettingsGlassControl(t, v, glass, solid, reduced, probe, true)
	}
}

// readerSettingsPopoverTester renders the reader pane with its reading
// settings popover open, so the popover's controls can be compared across
// appearance modes the same way the settings window's pages are.
func readerSettingsPopoverTester(t *testing.T, glass, reduce bool) (*runtimeView, *ui.Tester) {
	t.Helper()
	theme := shellTheme("light", false)
	v := &runtimeView{
		settings: store.DefaultSettings(),
		selected: &store.Item{ID: 1, Content: "<p>Body</p>"},
	}
	v.settings.Language, v.settings.LiquidGlass = "en", glass
	tt := ui.NewTesterWith(func(c *ui.Context) {
		c.SetTheme(&theme)
		ui.Box(c).Fill().Background(theme.Background).Children(func() { v.readerPane(c) })
	}, 360, 600, ui.TesterOptions{Preferences: ui.Preferences{ReduceTransparency: reduce, TextScale: 1}})
	if err := tt.Click(v.text("reader.settings.title")); err != nil {
		t.Fatal(err)
	}
	return v, tt
}

// TestReaderSettingsPopoverAdoptsGlass checks that the reader toolbar's
// reading settings popover draws its stepper, font menu and segmented options
// in the same material as the settings window, and falls back to solid
// surfaces when glass is off or Reduce Transparency is requested.
func TestReaderSettingsPopoverAdoptsGlass(t *testing.T) {
	v, glass := readerSettingsPopoverTester(t, true, false)
	_, solid := readerSettingsPopoverTester(t, false, false)
	_, reduced := readerSettingsPopoverTester(t, true, true)
	for _, probe := range []settingsGlassProbe{
		{ui.RoleButton, "native.increase"},
		{ui.RoleMenuButton, "reader.settings.chooseFont"},
		{ui.RoleRadio, "reader.lineHeight.compact"},
		{ui.RoleRadio, "reader.width.narrow"},
	} {
		assertSettingsGlassControl(t, v, glass, solid, reduced, probe, true)
	}
}
