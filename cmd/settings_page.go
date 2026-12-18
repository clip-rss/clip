package main

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/logging"
	"github.com/clip-rss/clip/internal/opmlbackup"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const (
	startupFilterKey     = "native_startup_filter"
	defaultStartupFilter = "unread"
)

// notificationHelpOS gates the help icon next to the notification mode to
// macOS: its copy explains ad-hoc signing, which only applies there. Tests
// override it to exercise both sides on the host platform.
var notificationHelpOS = runtime.GOOS

type settingsPageState struct {
	tab, proxyHost, proxyPort string
	initialized, busy         bool
	action                    string
	feedback                  feedbackMessage
	error                     string
	webdav                    api.WebDAVInput
	hasPassword               bool
	retention                 float64
	backupStatus              opmlbackup.Status
	backups                   []opmlbackup.BackupInfo
	changelog                 string
	changelogOpen             bool
	changelogError            bool
	changelogOptions          *markdown.Options
	noticeHelpOpen            bool
	noticeHelpDismissed       bool
	ai                        api.SummaryConfigInput
	aiHasKey                  bool
	cache                     store.CacheStats
	progress                  float64
	progressLabel             string
	feedbackRevision          uint64
	toast                     messageToastState
	backupToast               messageToastState
}

func (v *runtimeView) initializeSettingsPage() {
	if v.settingsPage.initialized {
		return
	}
	s := &v.settingsPage
	s.initialized, s.retention = true, 7
	s.proxyHost, s.proxyPort = v.settings.ProxyHost, strconv.Itoa(v.settings.ProxyPort)
	if v.services == nil {
		return
	}
	if cfg, err := v.services.Business.WebDAV.GetWebDAVConfig(); err == nil {
		s.webdav = api.WebDAVInput{URL: cfg.URL, Username: cfg.Username}
		s.hasPassword = cfg.HasPassword
	} else {
		v.setSettingsError(err.Error())
	}
	if cfg, err := v.services.Business.Summary.GetSummaryConfig(); err == nil {
		s.ai = api.SummaryConfigInput{BaseURL: cfg.BaseURL, Model: cfg.Model, Language: cfg.Language, MaxChars: cfg.MaxChars}
		s.aiHasKey = cfg.HasAPIKey
	} else {
		v.setSettingsError(err.Error())
	}
	if cfg, err := v.services.Business.OPMLBackup.GetOPMLBackupConfig(); err == nil {
		s.retention = float64(cfg.Retention)
	}
	s.backupStatus, _ = v.services.Business.OPMLBackup.GetOPMLBackupStatus()
	s.cache, _ = v.services.Business.Settings.GetCacheStats()
}

func (v *runtimeView) closeSettingsPage() {
	v.closeChangelog()
	v.closeRemoteOPML()
	if v.requests != nil {
		v.requests.CancelSettings()
	}
	v.settingsPage.busy = false
	v.settingsPage.action = ""
	v.settingsPage.webdav.Password = ""
	v.settingsPage.ai.APIKey = ""
	v.setSettingsMessage(feedbackMessage{})
}

func (v *runtimeView) settingsOperation(action string, work func(context.Context) (feedbackMessage, error), after func()) {
	s := &v.settingsPage
	if s.busy || v.requests == nil {
		return
	}
	s.busy, s.action = true, action
	v.setSettingsMessage(feedbackMessage{})
	logging.Printf("settings", "management operation started")
	s.progress, s.progressLabel = 0, ""
	v.requests.SettingsOperation(func(ctx context.Context) func() {
		message, err := work(ctx)
		return func() {
			s.busy, s.action = false, ""
			if err != nil {
				if action == "native.viewChangelog" {
					s.changelogError = true
				}
				v.setSettingsError(err.Error())
				logging.Warnf("settings", "management operation failed")
				return
			}
			v.setSettingsMessage(message)
			logging.Printf("settings", "management operation completed")
			if after != nil {
				after()
			}
		}
	})
}

// settingsSidebarWidth is the room the settings pages keep on the left.
const settingsSidebarWidth float32 = 200

func (v *runtimeView) nativeSettingsFields(c *ui.Context) {
	v.initializeSettingsPage()
	s := &v.settingsPage
	if s.tab == "" {
		s.tab = "general"
	}
	tab := s.tab
	ui.Column(c.Key("settings-page")).Fill().MinHeight(0).Children(func() {
		row := ui.Row(c.Key("settings-body")).Fill().MinHeight(0).AlignItems(ui.Stretch)
		row.Children(func() {
			v.settingsTabs(c)
			ui.Divider(c)
			ui.Column(c.Key("settings-main")).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
				scroll := ui.Scroll(c.Key("settings-content/" + tab)).FillWidth().Grow(1).MinHeight(0).Label(v.text("settings.tabs." + tab))
				scroll.Children(func() {
					body := ui.Column(c).FillWidth().Padding(20, 24).Gap(12)
					if tab == "about" {
						// Scroll children have unbounded height, so center the
						// summary in the viewport's measured height while keeping
						// the page scrollable. The scroll is keyed by page, so
						// the frame that first builds About has no bounds of its
						// own: reading them would give 0, lay the summary out at
						// the top, and jump it down a frame later, which reads as
						// a flash. The body row holds every page and keeps its
						// height, so take the viewport from it instead.
						height := row.Bounds().H
						body.MinHeight(height).Justify(ui.Center)
						if height == 0 {
							c.Invalidate()
						}
					}
					body.Children(func() { v.settingsContent(c) })
				})
			})
		})
	})
	v.changelogDialog(c)
	v.renderSettingsFeedback(c)
}

// settingsTabIconSize is the icon each page shows in the settings sidebar.
const settingsTabIconSize float32 = 16

// settingsNewBadge is the tag the About tab shows to the right of its label
// while an update is available. It is the same in every language.
const settingsNewBadge = "NEW"

// settingsNewBadgeSize is the font size of the tag and its pill height.
const (
	settingsNewBadgeFontSize float32 = 10
	settingsNewBadgeHeight   float32 = 15
	settingsNewBadgePadX     float32 = 5
	// settingsNewBadgeLift raises the tag's text above the line box's
	// middle: its capitals sit on the baseline, whose descent would
	// otherwise leave them low in the pill.
	settingsNewBadgeLift float32 = 2.5
)

// drawSettingsNewBadge paints the tag to the right of a sidebar row's label.
// The row draws the label itself, so the tag measures the text to sit
// immediately after it.
func drawSettingsNewBadge(p *ui.Painter, theme *ui.Theme, row ui.Rect, iconLeft float32, label string) {
	labelW, _ := p.MeasureText(0, ui.Span{Text: label, Size: theme.FontSize})
	textW, textH := p.MeasureText(0, ui.Span{Text: settingsNewBadge, Size: settingsNewBadgeFontSize, Weight: 700})
	width := textW + 2*settingsNewBadgePadX
	x := row.X + iconLeft + settingsTabIconSize + theme.Space(2) + labelW + theme.Space(1)
	y := row.Y + (row.H-settingsNewBadgeHeight)/2
	p.Fill(ui.Rect{X: x, Y: y, W: width, H: settingsNewBadgeHeight}, theme.Danger, settingsNewBadgeHeight/2)
	p.RichText(x+settingsNewBadgePadX, y+(settingsNewBadgeHeight-textH)/2-settingsNewBadgeLift, 0, ui.Span{
		Text: settingsNewBadge, Size: settingsNewBadgeFontSize, Weight: 700, Color: ui.RGB(255, 255, 255),
	})
}

// settingsTabs lists the settings pages on the left. It is MyGo's Sidebar, so
// the pointer, the arrows, Home, End and typing choose a page, and assistive
// technology reads a tree. The chosen page takes the accent color of the
// selected theme: the sidebar grays it while it has no focus, which in a
// settings window would not follow the theme.
func (v *runtimeView) settingsTabs(c *ui.Context) {
	s := &v.settingsPage
	if s.tab == "" {
		s.tab = "general"
	}
	theme := c.Theme()
	tabs := []struct {
		id   string
		icon *ui.SVG
	}{
		{"general", settingCogIcon},
		{"reading", settingBookIcon},
		{"theme", settingPaletteIcon},
		{"notification", settingBellIcon},
		{"accessibility", settingAccessibilityIcon},
		{"proxy", settingWaypointsIcon},
		{"backup", settingCloudSyncIcon},
		{"data", settingDatabaseIcon},
		{"ai", settingSparklesIcon},
		{"shortcuts", settingShortcutsIcon},
		{"about", settingInfoIcon},
	}
	ui.Sidebar(c.Key("settings-tabs"), &s.tab, func() {
		updateAvailable := v.updater != nil && v.updater.updateAvailable
		for _, tab := range tabs {
			chosen := tab.id == s.tab
			// SidebarItem colors its own icon for a focused sidebar, but this
			// one forces the accent fill on the chosen row in every focus
			// state, which would swallow an icon in the accent color. Leave
			// the room a leading icon takes and paint the icon after the row
			// background, so it follows the selection like the label does.
			// Draw rather than DrawOver: SidebarItem keeps the focus ring in
			// its DrawOver slot, and there is one slot.
			iconLeft := theme.Space(2)
			label := v.text("settings.tabs." + tab.id)
			item := ui.SidebarItem(c, tab.id, nil, label).
				PaddingLeft(iconLeft + settingsTabIconSize + theme.Space(2))
			iconColor := theme.Accent
			if chosen {
				item.Background(theme.Accent).TextColor(theme.AccentText)
				iconColor = theme.AccentText
			}
			if updateAvailable && tab.id == "about" {
				item.Description(label + " · " + v.text("updater.updateAvailable"))
			}
			item.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Icon(tab.icon, ui.Rect{
					X: r.X + iconLeft, Y: r.Y + (r.H-settingsTabIconSize)/2,
					W: settingsTabIconSize, H: settingsTabIconSize,
				}, iconColor)
				if updateAvailable && tab.id == "about" {
					drawSettingsNewBadge(p, theme, r, iconLeft, label)
				}
			})
		}
	}).Width(settingsSidebarWidth).FillHeight().Label(v.text("settings.title"))
}

func (v *runtimeView) settingsContent(c *ui.Context) {
	s := &v.settingsPage
	cancelable := s.busy
	switch s.action {
	// Restore stages the selected backup and reports progress inside its own
	// button; the top cancel button is not offered for it. Exports (OPML and
	// database backup) and connection tests also report progress inside their
	// own button.
	case "settings.proxy.testBtn", "settings.backup.webdav.test", "settings.backup.opml.refresh", "settings.ai.test", "native.viewChangelog", "settings.data.restoreBtn", "settings.data.export", "settings.data.backupBtn":
		cancelable = false
	}
	if cancelable {
		v.settingsButton(c, v.text("native.cancel")).OnClick(func() {
			if v.remoteOPML.busy {
				v.closeRemoteOPML()
				return
			}
			v.requests.CancelSettings()
			logging.Printf("settings", "management operation canceled")
			s.busy, s.action = false, ""
			v.setSettingsMessage(feedbackMessage{key: "native.settingsCanceled"})
		})
	}
	switch s.tab {
	case "reading":
		v.settingsReading(c, false)
		v.settingsReading(c, true)
	case "theme":
		settingsRows(c,
			func(c *ui.Context) {
				v.settingsChoice(c, "settings.theme.theme", "settings.theme.themeDesc", v.settings.Theme, []string{"system", "light", "dark"}, "theme.", func(value string) {
					v.updateAppearance(func(s *store.Settings) { s.Theme = value })
				})
			},
			v.settingsAccent,
		)
	case "notification":
		badgeLabel := "native.unreadBadge"
		badgeDescription := "settings.notification.unreadBadgeDesc"
		if runtime.GOOS == "windows" {
			badgeLabel = "settings.notification.unreadBadgeWin"
			badgeDescription = "settings.notification.unreadBadgeWinDesc"
		}
		var notificationHelp func(*ui.Context)
		if notificationHelpOS == "darwin" {
			notificationHelp = func(c *ui.Context) {
				v.settingsHelp(c, &s.noticeHelpOpen, &s.noticeHelpDismissed, v.text("settings.notification.help"))
			}
		}
		settingsRows(c,
			func(c *ui.Context) {
				v.settingsChoiceExtra(c, "settings.notification.title", "settings.notification.modeDesc", v.settings.NotificationMode, []string{"each", "summary", "off"}, "settings.notification.", notificationHelp, func(value string) {
					v.updateAppearance(func(s *store.Settings) { s.NotificationMode = value })
				})
			},
			func(c *ui.Context) {
				v.settingsToggle(c, badgeLabel, badgeDescription, v.settings.ShowUnreadBadge, func(value bool) {
					v.updateAppearance(func(s *store.Settings) { s.ShowUnreadBadge = value })
					if err := v.services.SyncBadge(context.Background()); err != nil {
						v.setSettingsError(err.Error())
					}
				})
			},
		)
	case "accessibility":
		settingsRows(c,
			func(c *ui.Context) {
				v.settingsToggle(c, "settings.accessibility.liquidGlass", "settings.accessibility.liquidGlassDesc", v.settings.LiquidGlass, func(value bool) { v.updateAppearance(func(s *store.Settings) { s.LiquidGlass = value }) })
			},
			func(c *ui.Context) {
				v.settingsToggle(c, "settings.accessibility.reduceMotion", "settings.accessibility.reduceMotionDesc", v.settings.ReduceMotion, func(value bool) { v.updateAppearance(func(s *store.Settings) { s.ReduceMotion = value }) })
			},
			func(c *ui.Context) {
				v.settingsToggle(c, "settings.accessibility.showFocusIndicator", "settings.accessibility.showFocusIndicatorDesc", v.settings.ShowFocusIndicator, func(value bool) { v.updateAppearance(func(s *store.Settings) { s.ShowFocusIndicator = value }) })
			},
		)
	case "proxy":
		v.settingsProxy(c)
	case "backup":
		v.settingsBackup(c)
	case "data":
		v.settingsData(c)
	case "ai":
		v.settingsAI(c)
	case "shortcuts":
		v.settingsShortcuts(c)
	case "about":
		v.settingsAbout(c)
	default:
		settingsRows(c,
			func(c *ui.Context) {
				v.settingsChoice(c, "settings.general.language", "settings.general.languageDesc", v.settings.Language, []string{"zh", "zh-TW", "en"}, "", func(value string) { v.updateAppearance(func(s *store.Settings) { s.Language = value }) })
			},
			func(c *ui.Context) {
				v.settingsChoice(c, "settings.general.startupFilter", "settings.general.startupFilterDesc", v.startupFilter, articleFilters[:], "article.filter.", func(value string) {
					if err := v.services.Store.SetJSONSetting(startupFilterKey, value); err != nil {
						v.setSettingsError(err.Error())
						return
					}
					v.startupFilter = value
					v.setSettingsMessage(feedbackMessage{})
				})
			},
			func(c *ui.Context) {
				v.settingsChoice(c, "settings.general.updateInterval", "settings.general.updateIntervalDesc", strconv.Itoa(v.settings.DefaultUpdateInterval), []string{"30", "60", "120", "0"}, "native.interval.", func(value string) {
					number, _ := strconv.Atoi(value)
					v.updateAppearance(func(s *store.Settings) { s.DefaultUpdateInterval = number })
				})
			},
			func(c *ui.Context) {
				v.settingsChoice(c, "settings.general.maxItems", "settings.general.maxItemsDesc", strconv.Itoa(v.settings.DefaultMaxItems), []string{"50", "100", "200", "500"}, "", func(value string) {
					number, _ := strconv.Atoi(value)
					v.updateAppearance(func(s *store.Settings) { s.DefaultMaxItems = number })
				})
			},
		)
	}
}

func (v *runtimeView) settingsReading(c *ui.Context, focus bool) {
	key := "settings.tabs.reading"
	family, size, line := v.settings.ReaderFontFamily, v.settings.ReaderFontSize, v.settings.ReaderLineHeight
	if focus {
		key = "toolbar.focusMode"
		family, size, line = v.settings.FocusFontFamily, v.settings.FocusFontSize, v.settings.FocusLineHeight
	}
	section := ui.Column(c.Key(key)).FillWidth().Gap(12)
	if focus {
		// Keep the focus-mode block visually separate from the reading block
		// above it, as the backup page separates its two sections.
		section.Margin(20, 0, 0)
	}
	section.Children(func() {
		ui.Text(c, v.text(key)).FontSize(18).Bold()
		families := []string{"sans", "serif", "mono"}
		for _, font := range v.readerFonts {
			families = append(families, font.id)
		}
		width := v.settings.ReaderWidth
		if focus {
			width = v.settings.FocusWidth
		}
		number := float64(size)
		items := []func(*ui.Context){
			func(c *ui.Context) {
				v.settingsChoice(c, "reader.settings.font", "", family, families, "", func(value string) {
					v.updateAppearance(func(s *store.Settings) {
						if focus {
							s.FocusFontFamily = value
						} else {
							s.ReaderFontFamily = value
						}
					})
					v.readerReflow = true
				})
			},
		}
		if !focus {
			items = append(items, func(c *ui.Context) {
				v.settingsItem(c, "settings.fonts.title", "native.settingsDescriptions.fonts", func(c *ui.Context) {
					v.settingsButton(c, v.text("reader.settings.fontNew")).Label(v.text("settings.fonts.title")).Disabled(v.showFontWindow == nil).OnClick(func() {
						if v.showFontWindow != nil {
							v.showFontWindow()
						}
					})
				})
			})
		}
		items = append(items,
			func(c *ui.Context) {
				v.settingsItem(c, "reader.settings.fontSize", "", func(c *ui.Context) {
					v.settingsNumberStepper(c, "size", &number, 10, 32,
						v.text("reader.settings.fontSize"),
						v.text("native.decrease"), v.text("native.increase"), false, func() {
							v.updateAppearance(func(s *store.Settings) {
								if focus {
									s.FocusFontSize = int(number)
								} else {
									s.ReaderFontSize = int(number)
								}
							})
							v.readerReflow = true
						})
				})
			},
			func(c *ui.Context) {
				v.settingsChoice(c, "reader.settings.lineHeight", "", strconv.FormatFloat(line, 'f', 1, 64), []string{"1.5", "1.8", "2.0"}, "", func(value string) {
					height, _ := strconv.ParseFloat(value, 64)
					v.updateAppearance(func(s *store.Settings) {
						if focus {
							s.FocusLineHeight = height
						} else {
							s.ReaderLineHeight = height
						}
					})
					v.readerReflow = true
				})
			},
			func(c *ui.Context) {
				v.settingsChoice(c, "reader.settings.width", "", width, []string{"640", "800", "full"}, "native.readerWidth.", func(value string) {
					v.updateAppearance(func(s *store.Settings) {
						if focus {
							s.FocusWidth = value
						} else {
							s.ReaderWidth = value
						}
					})
					v.readerReflow = true
				})
			},
		)
		if !focus {
			items = append(items,
				func(c *ui.Context) {
					v.settingsChoice(c, "settings.reading.autoMarkRead", "settings.reading.autoMarkReadDesc", strconv.Itoa(v.settings.AutoMarkReadDelay), []string{"0", "2000", "5000", "-1"}, "native.autoMark.", func(value string) {
						delay, _ := strconv.Atoi(value)
						v.updateAppearance(func(s *store.Settings) { s.AutoMarkReadDelay = delay })
						if v.requests != nil {
							v.requests.CancelAutoRead()
						}
					})
				},
			)
		}
		settingsRows(c, items...)
	})
}

func (v *runtimeView) settingsProxy(c *ui.Context) {
	s := &v.settingsPage
	settingsRows(c,
		func(c *ui.Context) {
			v.settingsItem(c, "settings.proxy.host", "settings.proxy.hostDesc", func(c *ui.Context) {
				ui.TextInput(c.Key("proxy-host"), &s.proxyHost).FillWidth().Label(v.text("settings.proxy.host")).Placeholder("127.0.0.1").Disabled(s.busy)
			})
		},
		func(c *ui.Context) {
			v.settingsItem(c, "settings.proxy.port", "", func(c *ui.Context) {
				ui.TextInput(c.Key("proxy-port"), &s.proxyPort).Width(120).Label(v.text("settings.proxy.port")).Placeholder("8080").Disabled(s.busy)
			})
		},
		func(c *ui.Context) {
			ui.Row(c.Key("proxy-actions")).FillWidth().Gap(8).Children(func() {
				v.settingsActionButton(c, "settings.proxy.testBtn", "settings.proxy.testBtn").Disabled(s.busy).OnClick(func() {
					host, port, err := parseProxy(s.proxyHost, s.proxyPort)
					if err != nil || host == "" {
						v.setSettingsError(v.text("settings.proxy.error"))
						return
					}
					service := v.services.Business.Settings
					v.settingsOperation("settings.proxy.testBtn", func(ctx context.Context) (feedbackMessage, error) {
						return feedbackMessage{key: "settings.proxy.success"}, api.TestProxyContext(ctx, service, host, port)
					}, nil)
				})
				v.settingsAccentButton(c, v.text("settings.proxy.save")).Disabled(s.busy).OnClick(func() {
					host, port, err := parseProxy(s.proxyHost, s.proxyPort)
					if err != nil {
						v.setSettingsError(v.text("settings.proxy.error"))
						return
					}
					v.updateAppearance(func(settings *store.Settings) { settings.ProxyHost, settings.ProxyPort = host, port })
					if v.interactions.settingsError == "" {
						v.setSettingsMessage(feedbackMessage{key: "settings.proxy.saved"})
					}
				})
			})
		},
	)
}

func parseProxy(host, port string) (string, int, error) {
	host, port = strings.TrimSpace(host), strings.TrimSpace(port)
	if host == "" {
		return "", 0, nil
	}
	value, err := strconv.Atoi(port)
	if err != nil || value < 1 || value > 65535 || strings.ContainsAny(host, "/\\?#@") {
		return "", 0, fmt.Errorf("invalid proxy")
	}
	return host, value, nil
}
