package main

import (
	"fmt"
	"strings"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) settingsDialog(c *ui.Context) {
	if v.showSettingsWindow != nil {
		return
	}
	wasOpen := v.interactions.settingsOpen
	shellModal(c.Key("settings-dialog"), &v.interactions.settingsOpen, func() {
		width, height := c.Size()
		ui.Scroll(c).Width(min(500, width-80)).MaxHeight(height - 140).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				v.settingsFields(c)
			})
		})
		v.shellGlassButton(c, v.text("reader.lightbox.close")).Label(v.text("reader.lightbox.close") + " · " + v.text("toolbar.settings")).Height(32).OnClick(func() { v.interactions.settingsOpen = false })
	})
	if v.interactions.settingsOpen {
		v.renderSettingsFeedback(c)
	}
	if wasOpen && !v.interactions.settingsOpen {
		v.interactions.settingsTrigger.Focus(c)
	}
}

func (v *runtimeView) settingsFields(c *ui.Context) {
	ui.Text(c, v.text("toolbar.settings")).FontSize(18).Bold()
	ui.Text(c, v.text("settings.theme.theme"))
	ui.Row(c).Gap(8).Children(func() {
		for _, theme := range []string{"system", "light", "dark"} {
			shellButton(c.Key(theme), v.text("theme."+theme)).Selected(v.settings.Theme == theme).OnClick(func() {
				v.updateAppearance(func(settings *store.Settings) { settings.Theme = theme })
			})
		}
	})
	ui.Text(c, v.text("settings.general.language"))
	ui.Row(c).Gap(8).Children(func() {
		for _, language := range []string{"zh", "zh-TW", "en"} {
			label := map[string]string{"zh": "简体中文", "zh-TW": "繁體中文", "en": "English"}[language]
			shellButton(c.Key(language), label).Selected(v.settings.Language == language).OnClick(func() {
				v.updateAppearance(func(settings *store.Settings) { settings.Language = language })
			})
		}
	})
	ui.Text(c, v.text("settings.reading.autoMarkRead"))
	ui.Row(c).FillWidth().Wrap().Gap(4).Children(func() {
		for _, option := range []struct {
			key   string
			delay int
		}{{"immediate", 0}, {"2s", 2000}, {"5s", 5000}, {"off", -1}} {
			shellButton(c.Key(option.key), v.text("settings.reading.autoMark."+option.key)).Selected(v.settings.AutoMarkReadDelay == option.delay).OnClick(func() {
				v.updateAppearance(func(settings *store.Settings) { settings.AutoMarkReadDelay = option.delay })
				if v.requests != nil {
					v.requests.CancelAutoRead()
				}
			})
		}
	})
	ui.Text(c, v.text("reader.settings.background"))
	ui.Row(c).Gap(8).Children(func() {
		for _, background := range []string{"default", "light", "dark"} {
			shellButton(c.Key("background-"+background), v.text("reader.background."+background)).Label(v.text("reader.settings.background") + " · " + v.text("reader.background."+background)).Selected(v.settings.ReaderBackground == background).OnClick(func() {
				v.updateAppearance(func(settings *store.Settings) { settings.ReaderBackground = background })
			})
		}
	})
	ui.Text(c, v.text("reader.backgroundDesc")).Wrap()
	v.managementControls(c)
}

func (v *runtimeView) openAddFeed() {
	if v.requests != nil {
		v.requests.CancelFeed()
	}
	v.interactions.addOpen = true
	v.interactions.feedError, v.interactions.feedTitle = "", ""
	v.interactions.preview, v.interactions.feedBusy, v.interactions.feedCategory = nil, false, 0
	if v.services != nil {
		categories, err := v.services.Business.Categories.ListCategories()
		if err != nil {
			v.interactions.feedError = err.Error()
		} else {
			v.interactions.feedCategories = categories
		}
	}
}

func (v *runtimeView) detectFeed() {
	state := &v.interactions
	if state.feedBusy || strings.TrimSpace(state.feedURL) == "" {
		return
	}
	state.feedBusy, state.feedError, state.preview = true, "", nil
	v.requests.PreviewFeed(strings.TrimSpace(state.feedURL), func(preview *api.FeedPreview, err error) {
		state.feedBusy = false
		if err != nil {
			state.feedError = err.Error()
			return
		}
		state.preview = preview
		state.feedTitle = preview.Title
	})
}

func (v *runtimeView) addDetectedFeed() {
	state := &v.interactions
	if state.feedBusy || state.preview == nil || state.preview.AlreadyAdded {
		return
	}
	state.feedBusy, state.feedError = true, ""
	v.requests.AddConfirmedFeed(state.preview.URL, state.feedTitle, state.feedCategory, func(feed *store.Feed, err error) {
		state.feedBusy = false
		if err != nil {
			state.feedError = err.Error()
			return
		}
		state.addOpen, state.preview, state.feedURL = false, nil, ""
		v.feeds, err = v.services.Business.Feeds.ListFeeds()
		if err != nil {
			v.status = err.Error()
			return
		}
		v.feedID = feed.ID
		v.categoryID = 0
		v.query = ""
		v.search()
		v.showMessage("feed.add.added", nil)
		state.addTrigger.Focus()
	})
}

func (v *runtimeView) addFeedDialog(c *ui.Context) {
	state := &v.interactions
	wasOpen := state.addOpen
	shellModalLayout(c.Key("add-feed-dialog"), &state.addOpen, 0, func() {
		width, height := c.Size()
		ui.Column(c).Width(min(520, width-40)).Children(func() {
			ui.Row(c).FillWidth().Height(56).Padding(0, 24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, v.text("feed.add.title")).FontSize(18).Bold().Grow(1)
				articleIconButton(c.Key("subscription-close"), clearIcon).Label(v.text("native.cancel") + " · " + v.text("feed.add.title")).
					Tooltip(v.text("native.cancel")).OnClick(func() { state.addOpen = false })
			})
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
			// Size already uses content DIPs after SetZoom; dividing again clips
			// feedback unnecessarily at 125/150 percent content zoom.
			ui.Scroll(c.Key("subscription-body")).FillWidth().MaxHeight(max(100, height-200)).Children(func() {
				ui.Column(c).FillWidth().Padding(20, 24).Gap(8).Children(func() {
					ui.Text(c, v.text("feed.add.url")).TextColor(c.Theme().TextMuted)
					ui.Row(c).FillWidth().Gap(12).Children(func() {
						ui.Box(c).Grow(1).MinWidth(0).Height(40).Children(func() {
							ui.TextInput(c.Key("feed-url"), &state.feedURL).FillWidth().Height(40).Padding(0, 40, 0, 12).Radius(8).Background(c.Theme().SurfaceHover).TextColor(c.Theme().Text).Bind(&state.feedURLInput).Label(v.text("feed.add.url")).Placeholder(v.text("feed.add.urlPlaceholder")).
								AutoFocus().Disabled(state.feedBusy).OnChange(func() { state.preview = nil; state.feedError = "" }).
								OnSubmit(func() {
									if state.preview == nil {
										v.detectFeed()
									} else {
										v.addDetectedFeed()
									}
								})
							icon, action := clipboardIcon, "feed.add.paste"
							if state.feedURL != "" {
								icon, action = clearIcon, "feed.add.clearUrl"
							}
							articleIconButton(c.Key("feed-url-action"), icon).Absolute().Right(6).Top(6).Label(v.text(action)).Tooltip(v.text(action)).Disabled(state.feedBusy).OnClick(func() {
								if state.feedURL != "" {
									state.feedURL = ""
								} else {
									state.feedURL = c.ReadClipboard()
								}
								state.preview, state.feedError = nil, ""
								state.feedURLInput.Focus(c)
							})
						})
						label := v.text("native.detectFeed")
						if state.feedBusy {
							label = v.text("native.loading")
						}
						shellPrimaryButton(c.Key("feed-detect"), label).Height(40).
							Disabled(state.feedBusy || strings.TrimSpace(state.feedURL) == "").OnClick(v.detectFeed)
					})
					if state.feedError != "" || state.preview != nil {
						ui.Scroll(c.Key("feed-result")).FillWidth().Margin(8, 0, 0).MaxHeight(140).Children(func() {
							ui.Column(c).FillWidth().Gap(16).Children(func() {
								resultBar := func(message string, color ui.Color, icon *ui.SVG, tooltip string, alert bool) {
									ui.Row(c).FillWidth().MinHeight(44).Padding(12).Radius(8).Background(color.Alpha(0.08)).Gap(8).Children(func() {
										ui.Icon(c, icon).Width(16).Height(16).TextColor(color)
										text := ui.Text(c, message).Grow(1).MinWidth(0).Wrap().TextColor(color).Tooltip(tooltip)
										if alert {
											text.Role(ui.RoleAlert)
										}
									})
								}
								if state.feedError != "" {
									resultBar(state.feedError, c.Theme().Danger, clearIcon, state.feedError, true)
								}
								if state.preview != nil {
									message := v.text("feed.add.searchOk") + "：" + state.preview.Title
									if state.preview.ItemCount > 0 {
										message += fmt.Sprintf(" (%d %s)", state.preview.ItemCount, v.text("settings.general.itemsUnit"))
									}
									resultBar(message, c.Theme().Accent, checkIcon, state.preview.URL, false)
									if state.preview.AlreadyAdded {
										resultBar(v.text("feed.add.alreadyAdded"), c.Theme().Danger, clearIcon, "", true)
									}
								}
							})
						})
					}
					if state.preview != nil && !state.preview.AlreadyAdded {
						ui.Text(c, v.text("feed.add.label")).Margin(8, 0, 0).TextColor(c.Theme().TextMuted)
						ui.TextInput(c.Key("feed-title"), &state.feedTitle).FillWidth().Height(40).Radius(8).Background(c.Theme().SurfaceHover).TextColor(c.Theme().Text).Label(v.text("feed.add.label")).Disabled(state.feedBusy).OnSubmit(v.addDetectedFeed)
						ui.Text(c, v.text("feed.add.folder")).Margin(8, 0, 0).TextColor(c.Theme().TextMuted)
						v.feedCategorySelect(c)
					}
				})
			})
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
			ui.Row(c).FillWidth().Height(64).Padding(0, 24).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1)
				v.shellGlassButton(c, v.text("native.cancel")).Height(40).OnClick(func() { state.addOpen = false })
				label := v.text("feed.add.title")
				if state.feedBusy {
					label = v.text("native.loading")
				}
				v.shellGlassPrimaryButton(c.Key("feed-submit"), label).Label(v.text("native.confirm")).Height(40).Disabled(state.feedBusy || state.preview == nil || state.preview.AlreadyAdded).
					OnClick(v.addDetectedFeed)
			})
		})
	})
	if wasOpen && !state.addOpen {
		if v.requests != nil {
			v.requests.CancelFeed()
		}
		state.feedBusy = false
		state.addTrigger.Focus(c)
	}
}

func (v *runtimeView) feedCategorySelect(c *ui.Context) {
	state := &v.interactions
	v.categorySelect(c, &state.feedCategory, state.feedCategories, state.feedBusy, "feed.add.folder")
}

func (v *runtimeView) categorySelect(c *ui.Context, selected *int64, categories []store.Category, disabled bool, labelKey string) {
	label := v.text("native.uncategorized")
	for _, category := range categories {
		if category.ID == *selected {
			label = category.Name
		}
	}
	selectCategory := ui.SelectBase(c.Key("feed-category"), selected)
	selectCategory.Trigger.FillWidth().Height(40).Padding(6, 12).Radius(shellButtonRadius).Background(c.Theme().SurfaceHover).TextColor(c.Theme().Text).Justify(ui.Start).Gap(8).Border(1, c.Theme().Border).Disabled(disabled).Label(v.text(labelKey)).Children(func() {
		ui.Text(c, label).Grow(1).MinWidth(0).SingleLine().Tooltip(label)
		ui.Icon(c, chevronDownIcon).Width(16).Height(16)
	})
	selectCategory.Popup(func(panel ui.Element) {
		options := shellMenuOptions(c)
		options.Panel(panel)
		ui.Scroll(c).MaxHeight(160).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				option := selectCategory.Item(0)
				options.Item(option)
				option.Children(func() { ui.Text(c, v.text("native.uncategorized")) })
				for _, category := range categories {
					option := selectCategory.Item(category.ID)
					options.Item(option)
					option.Children(func() { ui.Text(c, category.Name) })
				}
			})
		})
	})
}

func (v *runtimeView) managementControls(c *ui.Context) {
	ui.Collapsible(c.Key("settings-management"), v.text("settings.data.title"), &v.interactions.managementOpen, func() {
		if message := v.statusText(); message != "" {
			feedback := ui.Text(c, message).Wrap().MaxLines(3).Tooltip(message).Role(ui.RoleStatus)
			if v.status != "" {
				feedback.Role(ui.RoleAlert).TextColor(c.Theme().Danger)
			}
		}
		v.settingsActionButton(c, "settings.data.import", "settings.data.import").Disabled(v.importing || v.importSource == nil).OnClick(v.importOPML)
		shellButton(c, v.text("settings.data.export")).OnClick(func() {
			if _, err := v.services.Business.OPML.ExportOPML(); err != nil {
				v.status = err.Error()
			}
		})
		shellButton(c, v.text("settings.data.backup")).OnClick(func() {
			if _, err := v.services.Business.Settings.BackupDatabase(); err != nil {
				v.status = err.Error()
			}
		})
		shellButton(c, v.text("settings.log.openDir")).OnClick(func() {
			if err := v.services.Business.System.OpenLogDir(); err != nil {
				v.status = err.Error()
			}
		})
		if v.showFontWindow != nil {
			shellButton(c, v.text("settings.fonts.title")).OnClick(v.showFontWindow)
		} else {
			v.fontControls(c)
		}
	})
}
