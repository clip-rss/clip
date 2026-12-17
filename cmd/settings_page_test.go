package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/clip-rss/clip/api"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestNativeSettingsReviewImages(t *testing.T) {
	directory := os.Getenv("CLIP_SETTINGS_REVIEW_IMAGES")
	if directory == "" {
		t.Skip("set CLIP_SETTINGS_REVIEW_IMAGES to render settings window images")
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		t.Fatal(err)
	}
	v, _ := actionFixture(t)
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, name := range []string{"light", "dark"} {
			v.settings.Language, v.settings.Theme = language, name
			for _, tab := range []string{"general", "reading", "theme", "notification", "accessibility", "proxy", "backup", "data", "ai", "shortcuts", "about"} {
				if tab != "general" && tab != "shortcuts" && tab != "theme" && (language != "zh" || name != "light") {
					continue
				}
				v.settingsPage.tab = tab
				tt := ui.NewTester(func(c *ui.Context) {
					theme := shellTheme(name, false)
					c.SetTheme(&theme)
					ui.Column(c).Fill().Background(theme.Background).Children(func() {
						ui.Row(c).FillWidth().Height(48).Padding(8, 16).Background(theme.Surface).Children(func() { ui.Text(c, v.text("toolbar.settings")) })
						childWindowContent(c, "toolbar.settings", v.nativeSettingsFields)
					})
				}, 900, 600)
				file, err := os.Create(filepath.Join(directory, language+"-"+name+"-"+tab+".png"))
				if err != nil {
					t.Fatal(err)
				}
				encodeErr, closeErr := png.Encode(file, tt.Image()), file.Close()
				if encodeErr != nil || closeErr != nil {
					t.Fatalf("settings image: %v %v", encodeErr, closeErr)
				}
			}
		}
	}
}

func TestAccessibilitySwitchesPersist(t *testing.T) {
	v, _ := actionFixture(t)
	v.settingsPage.tab = "accessibility"
	tt := ui.NewTester(v.nativeSettingsFields, 640, 600)
	before := v.settings
	for _, key := range []string{"settings.accessibility.liquidGlass", "settings.accessibility.reduceMotion", "settings.accessibility.showFocusIndicator"} {
		control, ok := tt.AccessByRole(ui.RoleSwitch, v.text(key))
		if !ok {
			t.Fatalf("missing switch: %s", key)
		}
		tt.ClickAt(control.Bounds.X+control.Bounds.W/2, control.Bounds.Y+control.Bounds.H/2)
	}
	saved, err := v.services.Business.Settings.GetSettings()
	if err != nil || saved.LiquidGlass == before.LiquidGlass || saved.ReduceMotion == before.ReduceMotion || saved.ShowFocusIndicator == before.ShowFocusIndicator || saved != v.settings {
		t.Fatalf("accessibility changes not persisted: %+v/%v", saved, err)
	}
}

func TestLiquidGlassSwitchUpdatesOpenWindows(t *testing.T) {
	v, _ := actionFixture(t)
	v.settingsPage.tab = "accessibility"
	settings := ui.NewTester(v.nativeSettingsFields, 640, 600)
	refreshes := 0
	v.appearanceChanged = func() { refreshes++ }
	probe := func() *ui.Tester {
		return ui.NewTester(func(c *ui.Context) {
			theme := shellTheme("light", false)
			c.SetTheme(&theme)
			ui.Box(c).Fill().Background(theme.Accent).Children(func() {
				ui.Box(c).Absolute().Left(20).Top(20).Size(120, 40).Radius(12).Material(v.readerMaterial())
				ui.Box(c).Absolute().Left(160).Top(20).Size(120, 40).Radius(12).Material(v.tintedButtonMaterial(theme.Accent))
			})
		}, 300, 80)
	}
	main, child := probe(), probe()
	glassImage := append([]byte(nil), main.Image().Pix...)
	for _, enabled := range []bool{false, true} {
		control, ok := settings.AccessByRole(ui.RoleSwitch, v.text("settings.accessibility.liquidGlass"))
		if !ok || control.Checked == enabled {
			t.Fatal("liquid glass switch has the wrong state")
		}
		settings.ClickAt(control.Bounds.X+control.Bounds.W/2, control.Bounds.Y+control.Bounds.H/2)
		if v.settings.LiquidGlass != enabled {
			t.Fatal("liquid glass setting did not change immediately")
		}
		for _, window := range []*ui.Tester{main, child} {
			window.Frame()
			if bytes.Equal(glassImage, window.Image().Pix) != enabled {
				t.Fatalf("open window did not switch liquid glass to %t", enabled)
			}
			if !enabled {
				red, green, blue, alpha := window.Image().At(80, 40).RGBA()
				if red != 243*257 || green != 244*257 || blue != 246*257 || alpha != 65535 {
					t.Fatal("disabled liquid glass should paint an opaque theme surface")
				}
				theme := shellTheme("light", false)
				want := theme.Accent.Alpha(0.85).Over(theme.Surface)
				red, green, blue, alpha = window.Image().At(220, 40).RGBA()
				if red != uint32(want.R)*257 || green != uint32(want.G)*257 || blue != uint32(want.B)*257 || alpha != 65535 {
					t.Fatal("disabled tinted buttons should paint an opaque accent surface")
				}
			}
		}
	}
	if refreshes != 2 {
		t.Fatalf("appearance updates=%d, want 2", refreshes)
	}
}

func TestAppReduceMotionKeepsSearchPanelWidthStable(t *testing.T) {
	v := &runtimeView{settings: store.Settings{Language: "en", ReduceMotion: true}}
	tt := ui.NewTester(func(c *ui.Context) {
		theme := shellTheme("light", false)
		v.applyWindowPreferences(c, &theme)
		v.shell(c, func() {})
	}, 1200, 800)
	openSearchPanel(t, tt, v)
	tt.Advance(20 * time.Millisecond)
	if bounds, ok := tt.Find(v.text("toolbar.search.placeholder")); !ok || bounds.W != 342 {
		t.Fatalf("search panel width changed after opening: %+v", bounds)
	}
}

func TestReducedMotionKeepsRefreshIndicatorSteady(t *testing.T) {
	for _, system := range []bool{false, true} {
		v := &runtimeView{settings: store.Settings{ReduceMotion: !system}}
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Padding(20).Children(func() {
				v.loadingIndicator(c).Size(20, 20).Label("Refreshing").Role(ui.RoleStatus)
			})
		}, 100, 100)
		tt.SetPreferences(ui.Preferences{ReduceMotion: system, TextScale: 1})
		tt.Frame()
		before := append([]byte(nil), tt.Image().Pix...)
		tt.Advance(400 * time.Millisecond)
		if !bytes.Equal(before, tt.Image().Pix) {
			t.Fatal("refresh indicator still spins with reduced motion")
		}
		if _, ok := tt.AccessByRole(ui.RoleStatus, "Refreshing"); !ok {
			t.Fatal("steady indicator lost accessible status")
		}
		v.settings.ReduceMotion = false
		tt.SetPreferences(ui.Preferences{TextScale: 1})
		tt.Frame()
		before = append(before[:0], tt.Image().Pix...)
		tt.Advance(400 * time.Millisecond)
		if bytes.Equal(before, tt.Image().Pix) {
			t.Fatal("refresh animation did not resume")
		}
	}
}

func TestFocusIndicatorChangesPaintingAndRetainsKeyboardFocus(t *testing.T) {
	v := &runtimeView{}
	tt := ui.NewTester(func(c *ui.Context) {
		theme := shellTheme("light", false)
		v.applyWindowPreferences(c, &theme)
		ui.Column(c).Fill().Padding(20).Children(func() { ui.Button(c, "Target") })
	}, 240, 100)
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Target") {
		t.Fatal("hiding focus indicator disabled keyboard focus")
	}
	hidden := append([]byte(nil), tt.Image().Pix...)
	v.settings.ShowFocusIndicator = true
	tt.Frame()
	if !tt.Focused("Target") || bytes.Equal(hidden, tt.Image().Pix) {
		t.Fatal("enabling focus indicator did not paint the keyboard target")
	}
	v.settings.ShowFocusIndicator = false
	tt.SetPreferences(ui.Preferences{HighContrast: true, TextScale: 1})
	tt.Frame()
	if bytes.Equal(hidden, tt.Image().Pix) {
		t.Fatal("desktop high contrast lost its focus indicator")
	}
}

func TestAccentSwatchesPersistAndApplyToWindows(t *testing.T) {
	v, _ := actionFixture(t)
	v.settings.Language, v.settingsPage.tab = "en", "theme"
	if err := v.services.Store.UpdateSettings(v.settings); err != nil {
		t.Fatal(err)
	}
	refreshes := 0
	v.appearanceChanged = func() { refreshes++ }
	tt := ui.NewTester(v.nativeSettingsFields, 640, 600)
	for _, choice := range accentPalette {
		control, ok := tt.AccessByRole(ui.RoleRadio, v.text("settings.theme.accentColor."+choice.id))
		if !ok {
			t.Fatalf("missing accent swatch: %s", choice.id)
		}
		if control.Checked != (choice.id == "blue") {
			t.Fatalf("swatch %s checked=%t, want %t", choice.id, control.Checked, choice.id == "blue")
		}
		if control.Bounds.W != control.Bounds.H {
			t.Fatalf("swatch %s is not circular: %+v", choice.id, control.Bounds)
		}
	}
	label := v.text("settings.theme.accentColor.purple")
	control, _ := tt.AccessByRole(ui.RoleRadio, label)
	tt.ClickAt(control.Bounds.X+control.Bounds.W/2, control.Bounds.Y+control.Bounds.H/2)
	saved, err := v.services.Business.Settings.GetSettings()
	if err != nil || saved.AccentColor != "purple" || v.settings.AccentColor != "purple" || refreshes != 1 {
		t.Fatalf("accent not persisted: %+v/%v refreshes=%d", saved, err, refreshes)
	}
	if got := colorHex(v.shellTheme("light", false).Accent); got != "#7c3aed" {
		t.Fatalf("window theme ignored accent: %s", got)
	}
	tt.Frame()
	if control, ok := tt.AccessByRole(ui.RoleRadio, label); !ok || !control.Checked {
		t.Fatal("selected swatch lost its accessible state")
	}
}

func TestSettingsChoicePersistsLocalizedFontValue(t *testing.T) {
	v, _ := actionFixture(t)
	v.settings.Language = "en"
	v.settingsPage.tab = "reading"
	tt := ui.NewTester(v.nativeSettingsFields, 640, 1000)
	control, ok := tt.AccessByRole(ui.RoleMenuButton, v.text("reader.settings.font"))
	if !ok {
		t.Fatal("font selector missing")
	}
	tt.ClickAt(control.Bounds.X+control.Bounds.W/2, control.Bounds.Y+control.Bounds.H/2)
	if err := tt.ChooseMenuItem(v.text("reader.font.mono")); err != nil {
		t.Fatal(err)
	}
	saved, err := v.services.Business.Settings.GetSettings()
	if err != nil || saved.ReaderFontFamily != "mono" || v.settings.ReaderFontFamily != "mono" {
		t.Fatalf("localized selector saved wrong font: %+v/%v", saved, err)
	}
}

func TestStartupFilterUsesSavedChoiceOnNextLaunch(t *testing.T) {
	v, next := actionFixture(t)
	read, unread := v.items[0].ID, v.items[1].ID
	if err := v.services.Business.Items.MarkRead(read); err != nil {
		t.Fatal(err)
	}
	v.loadItems(false)
	next()
	if v.interactions.filter != "unread" || len(v.items) != 1 || v.items[0].ID != unread {
		t.Fatalf("startup list did not default to unread: filter=%q items=%v", v.interactions.filter, v.items)
	}

	tt := ui.NewTester(v.nativeSettingsFields, 640, 600)
	label := v.text("settings.general.startupFilter")
	control, ok := tt.AccessByRole(ui.RoleMenuButton, label)
	if !ok || !tt.HasText(v.text("article.filter.unread")) {
		t.Fatal("startup filter selector does not show Unread")
	}
	tt.ClickAt(control.Bounds.X+control.Bounds.W/2, control.Bounds.Y+control.Bounds.H/2)
	labels := make([]string, 0, len(articleFilters))
	for _, filter := range articleFilters {
		labels = append(labels, v.text("article.filter."+filter))
	}
	if !slices.Equal(tt.Menu(), labels) {
		t.Fatalf("unexpected startup filter choices: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(v.text("article.filter.all")); err != nil {
		t.Fatal(err)
	}
	if v.startupFilter != "all" || v.interactions.filter != "unread" || len(v.items) != 1 {
		t.Fatal("saving the startup filter changed the running article list or failed to update the preference")
	}
	v.setFilter("read")
	next()
	if v.startupFilter != "all" {
		t.Fatal("temporary filter changed the startup preference")
	}

	reopened, err := newRuntimeView(v.services)
	if err != nil {
		t.Fatal(err)
	}
	reopened.requests = v.requests
	reopened.loadItems(false)
	next()
	if reopened.startupFilter != "all" || reopened.interactions.filter != "all" || len(reopened.items) != 2 {
		t.Fatalf("reopened list did not use the saved filter: filter=%q items=%v", reopened.interactions.filter, reopened.items)
	}
}

func TestProxyInputValidation(t *testing.T) {
	for _, test := range []struct {
		host, port string
		valid      bool
	}{{"", "bad", true}, {" 127.0.0.1 ", "8080", true}, {"localhost", "65535", true}, {"localhost", "0", false}, {"localhost", "65536", false}, {"localhost", "12bad", false}, {"https://proxy", "80", false}} {
		_, _, err := parseProxy(test.host, test.port)
		if (err == nil) != test.valid {
			t.Errorf("%q/%q: %v", test.host, test.port, err)
		}
	}
}

func TestSettingsSaveFailureKeepsCommittedStateAndProxyDraft(t *testing.T) {
	v, _ := actionFixture(t)
	v.initializeSettingsPage()
	v.settingsPage.tab, v.settingsPage.proxyHost, v.settingsPage.proxyPort = "proxy", "127.0.0.1", "8080"
	tt := ui.NewTester(v.nativeSettingsFields, 640, 600)
	before := v.settings
	if err := v.services.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	clickSettingsButton(t, tt, v.text("settings.proxy.save"))
	if v.settings != before || v.interactions.settingsError == "" || v.settingsPage.proxyHost != "127.0.0.1" || v.settingsPage.proxyPort != "8080" {
		t.Fatal("failed save changed committed settings or discarded proxy draft")
	}
	if !tt.HasText(v.interactions.settingsError) {
		t.Fatal("failure is hidden in child window")
	}
}

func TestSettingsWindowCancellationRejectsQueuedResult(t *testing.T) {
	v, _ := actionFixture(t)
	v.requests.Close()
	queue := make(chan func(), 1)
	v.requests = clipruntime.NewReaderRequests(context.Background(), v.services, clipruntime.HostFuncs{UpdateFn: func(_ context.Context, apply func()) error {
		queue <- apply
		return nil
	}})
	t.Cleanup(v.requests.Close)
	v.settingsOperation("settings.data.export", func(context.Context) (feedbackMessage, error) {
		return feedbackMessage{key: "native.settingsExported"}, nil
	}, func() { v.settingsPage.changelog = "stale" })
	var apply func()
	select {
	case apply = <-queue:
	case <-time.After(5 * time.Second):
		t.Fatal("settings result did not enter the UI queue")
	}
	v.closeSettingsPage()
	apply()
	if v.settingsPage.busy || v.settingsPage.changelog != "" {
		t.Fatal("closed settings accepted stale management result")
	}
}

func TestNativeSettingsAllTabsHaveTranslatedControls(t *testing.T) {
	v, _ := actionFixture(t)
	for _, language := range []string{"zh", "zh-TW", "en"} {
		v.settings.Language = language
		for _, tab := range []string{"general", "reading", "theme", "notification", "accessibility", "proxy", "backup", "data", "ai", "shortcuts", "about"} {
			v.settingsPage.tab = tab
			tt := ui.NewTester(v.nativeSettingsFields, 640, 1000)
			if !tt.HasText(v.text("settings.tabs." + tab)) {
				t.Fatalf("missing tab %s/%s", language, tab)
			}
			if tab == "proxy" {
				if _, ok := tt.AccessByRole(ui.RoleTextField, v.text("settings.proxy.host")); !ok {
					t.Fatal("proxy has no accessible input")
				}
			}
		}
	}
}

func TestSettingsTabsSwitchByClickAndKeyboard(t *testing.T) {
	v, _ := actionFixture(t)
	for _, language := range []string{"zh", "zh-TW", "en"} {
		v.settings.Language, v.settingsPage.tab = language, "general"
		tt := ui.NewTester(v.nativeSettingsFields, 900, 600)
		bar, ok := tt.AccessByRole(ui.RoleTree, v.text("settings.title"))
		if !ok {
			t.Fatal("settings tabs missing")
		}
		for _, tab := range []string{"reading", "theme", "notification", "accessibility", "proxy", "backup", "data", "ai", "shortcuts", "about", "general"} {
			label := v.text("settings.tabs." + tab)
			item, ok := tt.AccessByRole(ui.RoleTreeItem, label)
			if !ok || item.Bounds.X < bar.Bounds.X || item.Bounds.X+item.Bounds.W > bar.Bounds.X+bar.Bounds.W+0.5 {
				t.Fatalf("tab outside sidebar: %s/%s %+v", language, tab, item.Bounds)
			}
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if v.settingsPage.tab != tab {
				t.Fatalf("tab click did not select page: %s/%s", language, tab)
			}
		}
		// The arrows choose among the pages while the sidebar has the focus.
		tt.Key(0, ui.KeyDown)
		tt.Frame()
		if v.settingsPage.tab != "reading" {
			t.Fatal("down arrow did not switch settings page")
		}
		tt.Key(0, ui.KeyUp)
		tt.Frame()
		if v.settingsPage.tab != "general" {
			t.Fatal("up arrow did not switch settings page")
		}
	}
}

func TestSettingsSidebarKeepsPagesOnTheLeftWhileResizing(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		t.Run(language, func(t *testing.T) {
			v, _ := actionFixture(t)
			v.settings.Language, v.settingsPage.tab = language, "about"
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Children(func() { v.nativeSettingsFields(c) })
			}, 760, 480)
			for _, size := range [][2]int{{760, 480}, {900, 600}, {1200, 800}, {760, 480}} {
				tt.SetSize(size[0], size[1])
				tt.Frame()
				bar, ok := tt.AccessByRole(ui.RoleTree, v.text("settings.title"))
				if !ok {
					t.Fatal("settings sidebar missing")
				}
				if math.Abs(float64(bar.Bounds.W-settingsSidebarWidth)) > 0.5 {
					t.Fatalf("%dx%d: sidebar is %.1f wide", size[0], size[1], bar.Bounds.W)
				}
				body, ok := tt.AccessByRole(ui.RoleScroll, v.text("settings.tabs.about"))
				if !ok || body.Bounds.X < bar.Bounds.X+bar.Bounds.W {
					t.Fatalf("%dx%d: content overlaps the sidebar: %+v", size[0], size[1], body.Bounds)
				}
				lastBottom := float32(0)
				for _, tab := range []string{"general", "reading", "theme", "notification", "accessibility", "proxy", "backup", "data", "ai", "shortcuts", "about"} {
					item, ok := tt.AccessByRole(ui.RoleTreeItem, v.text("settings.tabs."+tab))
					if !ok || item.Bounds.X < bar.Bounds.X || item.Bounds.X+item.Bounds.W > bar.Bounds.X+bar.Bounds.W {
						t.Fatalf("%dx%d: tab outside sidebar: %s %+v", size[0], size[1], tab, item.Bounds)
					}
					lastBottom = max(lastBottom, item.Bounds.Y+item.Bounds.H)
				}
				if lastBottom > bar.Bounds.Y+bar.Bounds.H+0.5 {
					t.Fatalf("%dx%d: tabs overflow the sidebar: %.1f > %.1f", size[0], size[1], lastBottom, bar.Bounds.Y+bar.Bounds.H)
				}
				if v.settingsPage.tab != "about" {
					t.Fatal("resize lost the selected page")
				}
				// The arrows must survive resizing too. Clicking another page
				// first gives the sidebar the focus.
				general, _ := tt.AccessByRole(ui.RoleTreeItem, v.text("settings.tabs.general"))
				tt.ClickAt(general.Bounds.X+general.Bounds.W/2, general.Bounds.Y+general.Bounds.H/2)
				tt.Key(0, ui.KeyDown)
				tt.Frame()
				if v.settingsPage.tab != "reading" {
					t.Fatal("resized sidebar lost keyboard navigation")
				}
				about, _ := tt.AccessByRole(ui.RoleTreeItem, v.text("settings.tabs.about"))
				tt.ClickAt(about.Bounds.X+about.Bounds.W/2, about.Bounds.Y+about.Bounds.H/2)
				tt.Frame()
			}
		})
	}
}

func TestNotificationHelpOpensOnHoverAndDismissesWithEscape(t *testing.T) {
	restore := notificationHelpOS
	notificationHelpOS = "darwin"
	t.Cleanup(func() { notificationHelpOS = restore })
	v, _ := actionFixture(t)
	v.settings.Language, v.settingsPage.tab = "en", "notification"
	helpText := v.text("settings.notification.help")
	tt := ui.NewTester(v.nativeSettingsFields, 640, 600)
	help, ok := tt.AccessByRole(ui.RoleImage, v.text("native.menuHelp"))
	if !ok {
		t.Fatal("notification help icon missing")
	}
	popup := func() bool {
		_, ok := tt.AccessByRole(ui.RolePopup, "")
		return ok
	}
	if popup() || tt.HasText(helpText) {
		t.Fatal("help popover is visible before hovering")
	}
	center := func() {
		tt.Move(help.Bounds.X+help.Bounds.W/2, help.Bounds.Y+help.Bounds.H/2)
		tt.Frame()
	}
	center()
	if !popup() || !v.settingsPage.noticeHelpOpen {
		t.Fatal("hovering the help icon did not show the popover")
	}
	if !tt.HasText(helpText) {
		t.Fatal("help popover does not show the help text")
	}
	info, ok := tt.Access(helpText)
	if !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatal("help text is not visible")
	}
	tt.Press(info.Bounds.X+2, info.Bounds.Y+4)
	tt.Move(info.Bounds.X+info.Bounds.W-2, info.Bounds.Y+info.Bounds.H-4)
	tt.Release(info.Bounds.X+info.Bounds.W-2, info.Bounds.Y+info.Bounds.H-4)
	tt.Key(ui.Cmd, ui.KeyC)
	if copied := tt.Clipboard(); !strings.Contains(copied, "codesign --force --deep --sign - /Applications/Clip.app") {
		t.Fatalf("help text is not selectable or copyable: %q", copied)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if popup() || v.settingsPage.noticeHelpOpen {
		t.Fatal("Escape did not dismiss the help popover")
	}
	tt.Move(0, 599)
	tt.Frame()
	if v.settingsPage.noticeHelpDismissed {
		t.Fatal("leaving the icon did not clear the help dismissal")
	}
	center()
	if !popup() {
		t.Fatal("help popover did not return after the pointer left and came back")
	}
}

func TestNotificationHelpHiddenOutsideMacOS(t *testing.T) {
	restore := notificationHelpOS
	notificationHelpOS = "windows"
	t.Cleanup(func() { notificationHelpOS = restore })
	v, _ := actionFixture(t)
	v.settings.Language, v.settingsPage.tab = "en", "notification"
	tt := ui.NewTester(v.nativeSettingsFields, 640, 600)
	if _, ok := tt.AccessByRole(ui.RoleImage, v.text("native.menuHelp")); ok {
		t.Fatal("notification help icon shown outside macOS")
	}
}

func TestUnreadBadgeSettingPersistsAndCanBeDisabled(t *testing.T) {
	v, _ := actionFixture(t)
	v.settingsPage.tab = "notification"
	v.settings = store.DefaultSettings()
	v.settings.Language = "en"
	tt := ui.NewTester(v.nativeSettingsFields, 640, 600)
	label := v.text("native.unreadBadge")
	if runtime.GOOS == "windows" {
		label = v.text("settings.notification.unreadBadgeWin")
	}
	control, ok := tt.AccessByRole(ui.RoleSwitch, label)
	if !ok {
		t.Fatal("missing unread switch")
	}
	tt.ClickAt(control.Bounds.X+control.Bounds.W/2, control.Bounds.Y+control.Bounds.H/2)
	settings, err := v.services.Business.Settings.GetSettings()
	if err != nil || settings.ShowUnreadBadge {
		t.Fatalf("badge did not disable: %+v/%v", settings, err)
	}
}

func TestUnreadBadgeLabelMatchesPlatform(t *testing.T) {
	v, _ := actionFixture(t)
	v.settings.Language, v.settingsPage.tab = "zh", "notification"
	tt := ui.NewTester(v.nativeSettingsFields, 900, 600)
	want := "显示未读角标"
	if runtime.GOOS == "windows" {
		want = "讨人嫌的红点"
	}
	if _, ok := tt.AccessByRole(ui.RoleSwitch, want); !ok {
		t.Fatalf("unread badge switch should be labelled %q on %s", want, runtime.GOOS)
	}
}

func TestFontProgressIgnoresCanceledAndDifferentFamilies(t *testing.T) {
	v := &runtimeView{fontLoading: true, fontDownloadID: "active"}
	v.businessEvent(api.FontDownloadProgressEvent, map[string]any{"id": "previous", "downloaded": int64(99), "total": int64(100)})
	if v.fontDownloaded != 0 {
		t.Fatal("different family changed progress")
	}
	v.businessEvent(api.FontDownloadProgressEvent, map[string]any{"id": "active", "downloaded": int64(50), "total": int64(100)})
	if v.fontDownloaded != 50 {
		t.Fatal("active progress was dropped")
	}
	v.fontLoading = false
	v.businessEvent(api.FontDownloadProgressEvent, map[string]any{"id": "active", "downloaded": int64(100), "total": int64(100)})
	if v.fontDownloaded != 50 {
		t.Fatal("canceled progress was accepted")
	}
}

func TestAboutBrowserFailureIsVisible(t *testing.T) {
	v, _ := actionFixture(t)
	v.settingsPage.tab = "about"
	tt := ui.NewTester(v.nativeSettingsFields, 900, 700)
	tt.FailOpenURL(errors.New("browser unavailable"))
	clickSettingsButton(t, tt, v.text("settings.about.links.reportBug"))
	if v.settingsPage.error == "" {
		t.Fatal("browser error was ignored")
	}
}

func clickSettingsButton(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	button, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatalf("missing settings button %q", label)
	}
	tt.ClickAt(button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2)
}

func TestSettingsRowsAndLanguageMenuAcrossLanguagesAndZoom(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			t.Run(fmt.Sprintf("%s/%g", language, zoom), func(t *testing.T) {
				v, _ := actionFixture(t)
				v.settings.Language = language
				v.settingsPage.tab = "general"
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetZoom(zoom)
					childWindowContent(c, "toolbar.settings", v.nativeSettingsFields)
				}, 900, 600)
				for _, key := range []string{"language", "startupFilter", "updateInterval", "maxItems"} {
					label := v.text("settings.general." + key)
					text, textOK := tt.AccessByRole(ui.RoleText, label)
					control, controlOK := tt.AccessByRole(ui.RoleMenuButton, label)
					description, descOK := tt.AccessByRole(ui.RoleText, v.text("settings.general."+key+"Desc"))
					if !textOK || !controlOK || !descOK {
						t.Fatalf("missing label, menu or description for %s", key)
					}
					if text.Bounds.X+text.Bounds.W > control.Bounds.X+0.5 || math.Abs(float64(text.Bounds.Y+text.Bounds.H/2-control.Bounds.Y-control.Bounds.H/2)) > 0.5 {
						t.Fatalf("label and menu are not aligned on the first row: %+v %+v", text.Bounds, control.Bounds)
					}
					if description.Bounds.Y < max(text.Bounds.Y+text.Bounds.H, control.Bounds.Y+control.Bounds.H) || math.Abs(float64(description.Bounds.X-text.Bounds.X)) > 0.5 {
						t.Fatalf("description is not below the first row: %+v", description.Bounds)
					}
					if control.Bounds.X+control.Bounds.W > 900.5 || description.Bounds.Y+description.Bounds.H > 600.5 {
						t.Fatalf("settings item is outside the window: %+v %+v", control.Bounds, description.Bounds)
					}
				}
				menu, _ := tt.AccessByRole(ui.RoleMenuButton, v.text("settings.general.language"))
				tt.ClickAt(menu.Bounds.X+menu.Bounds.W/2, menu.Bounds.Y+menu.Bounds.H/2)
				if !slices.Equal(tt.Menu(), []string{"简体中文", "繁體中文", "English"}) {
					t.Fatalf("language menu contains incorrect choices: %v", tt.Menu())
				}
				if err := tt.ChooseMenuItem("English"); err != nil {
					t.Fatal(err)
				}
				saved, err := v.services.Store.GetSettings()
				if err != nil || saved.Language != "en" || v.settings.Language != "en" || !tt.Focused(v.text("settings.general.language")) {
					t.Fatalf("language change did not persist or keep menu focus: %+v/%v", saved, err)
				}
				for _, key := range []ui.Key{ui.KeyEnter, ui.KeySpace, ui.KeyDown} {
					tt.Key(0, key)
					if tt.Menu() == nil {
						t.Fatalf("focused menu did not open with key %v", key)
					}
					tt.CloseMenu()
				}
			})
		}
	}
}

func TestSettingsTabsFitTheSidebar(t *testing.T) {
	options := childWindowOptions("toolbar.settings")
	for _, language := range []string{"zh", "zh-TW", "en"} {
		t.Run(language, func(t *testing.T) {
			view := &runtimeView{settings: store.DefaultSettings()}
			view.settings.Language = language
			view.settingsPage.tab = "general"
			tt := ui.NewTester(func(c *ui.Context) {
				theme := view.shellTheme("light", false)
				view.applyWindowPreferences(c, &theme)
				ui.Column(c).Fill().Children(func() {
					childWindowTitleBar(c, view.text("toolbar.settings"))
					view.nativeSettingsFields(c)
				})
			}, options.Width, options.Height)
			bar, ok := tt.AccessByRole(ui.RoleTree, view.text("settings.title"))
			if !ok {
				t.Fatal("settings sidebar missing")
			}
			previousBottom := bar.Bounds.Y
			for _, tab := range []string{"general", "reading", "theme", "notification", "accessibility", "proxy", "backup", "data", "ai", "shortcuts", "about"} {
				item, ok := tt.AccessByRole(ui.RoleTreeItem, view.text("settings.tabs."+tab))
				if !ok || item.Bounds.X < bar.Bounds.X || item.Bounds.X+item.Bounds.W > bar.Bounds.X+bar.Bounds.W+0.5 {
					t.Fatalf("%s tab does not fit the sidebar: %+v (found=%t)", tab, item.Bounds, ok)
				}
				if item.Bounds.Y < previousBottom-0.5 {
					t.Fatalf("%s tab is not stacked below the previous one: %+v", tab, item.Bounds)
				}
				previousBottom = item.Bounds.Y + item.Bounds.H
			}
			if previousBottom > bar.Bounds.Y+bar.Bounds.H+0.5 {
				t.Fatalf("tabs overflow the sidebar: %.1f > %.1f", previousBottom, bar.Bounds.Y+bar.Bounds.H)
			}
		})
	}
}

func TestSettingsTabsStayFixedWhileContentScrolls(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, zoom := range []float32{1, 1.25, 1.5} {
			for _, tab := range []string{"reading", "backup"} {
				t.Run(fmt.Sprintf("%s/%g/%s", language, zoom, tab), func(t *testing.T) {
					v, _ := actionFixture(t)
					v.settings.Language, v.settingsPage.tab = language, tab
					tt := ui.NewTester(func(c *ui.Context) {
						c.SetZoom(zoom)
						ui.Column(c).Fill().Children(func() {
							ui.Box(c).FillWidth().Height(48).Shrink(0)
							childWindowContent(c, "toolbar.settings", v.nativeSettingsFields)
						})
					}, 900, 600)
					bar, ok := tt.AccessByRole(ui.RoleTree, v.text("settings.title"))
					if !ok {
						t.Fatal("settings tabs missing")
					}
					body, ok := tt.AccessByRole(ui.RoleScroll, v.text("settings.tabs."+tab))
					if !ok || body.Bounds.X < bar.Bounds.X+bar.Bounds.W {
						t.Fatal("scrolling content overlaps settings tabs")
					}
					before := append([]byte(nil), tt.Image().Pix...)
					tt.Scroll(body.Bounds.X+body.Bounds.W/2, body.Bounds.Y+body.Bounds.H*0.75, 0, 300)
					tt.Frame()
					if bytes.Equal(before, tt.Image().Pix) {
						t.Fatal("long settings page did not scroll")
					}
					after, ok := tt.AccessByRole(ui.RoleTree, v.text("settings.title"))
					if !ok || after.Bounds != bar.Bounds || v.settingsPage.tab != tab {
						t.Fatal("scrolling moved the settings tabs or changed selection")
					}
					general, ok := tt.AccessByRole(ui.RoleTreeItem, v.text("settings.tabs.general"))
					if !ok {
						t.Fatal("general tab disappeared after scrolling")
					}
					tt.ClickAt(general.Bounds.X+general.Bounds.W/2, general.Bounds.Y+general.Bounds.H/2)
					menu, ok := tt.AccessByRole(ui.RoleMenuButton, v.text("settings.general.language"))
					if !ok || v.settingsPage.tab != "general" || menu.Bounds.X < bar.Bounds.X+bar.Bounds.W || menu.Bounds.Y+menu.Bounds.H > 600 {
						t.Fatal("switching tabs inherited the previous page scroll offset")
					}
				})
			}
		}
	}
}

func TestReadingPageSectionsHaveGap(t *testing.T) {
	v, _ := actionFixture(t)
	v.settings.Language, v.settingsPage.tab = "zh", "reading"
	tt := ui.NewTester(v.nativeSettingsFields, 900, 1400)
	focusTitle, ok := tt.AccessByRole(ui.RoleText, v.text("toolbar.focusMode"))
	if !ok {
		t.Fatal("focus mode section title missing")
	}
	label, labelOK := tt.AccessByRole(ui.RoleText, v.text("settings.reading.autoMarkRead"))
	desc, descOK := tt.AccessByRole(ui.RoleText, v.text("settings.reading.autoMarkReadDesc"))
	choice, choiceOK := tt.AccessByRole(ui.RoleMenuButton, v.text("settings.reading.autoMarkRead"))
	if !labelOK || !descOK || !choiceOK {
		t.Fatal("last reading settings row is incomplete")
	}
	bottom := max(label.Bounds.Y+label.Bounds.H, desc.Bounds.Y+desc.Bounds.H, choice.Bounds.Y+choice.Bounds.H)
	if gap := focusTitle.Bounds.Y - bottom; gap < 24 {
		t.Fatalf("focus mode section sits %.1f DIP below the reading section, want at least 24", gap)
	}
}
