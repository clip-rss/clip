package main

import (
	"context"
	_ "embed"
	"strings"

	"github.com/clip-rss/clip/api"
	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"github.com/clip-rss/clip/internal/reading"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

//go:embed assets/appicon.png
var aboutLogoPNG []byte

var aboutLogo = func() ui.ImageSource {
	image, err := ui.DecodeImage(aboutLogoPNG)
	if err != nil {
		panic(err)
	}
	return image
}()

const changelogPageURL = "https://github.com/clip-rss/clip/blob/main/CHANGELOG.md"

func (v *runtimeView) settingsAbout(c *ui.Context) {
	ui.Column(c.Key("about-summary")).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Image(c, aboutLogo).Size(128, 128).Fit(ui.Contain).Label(v.text("settings.about.appName")).Margin(0, 0, 8)
		ui.Text(c, v.text("settings.about.appName")).FontSize(28).Bold()
		ui.Text(c, i18n.Text(v.settings.Language, "settings.about.version", map[string]string{"version": v.services.Business.System.Version()})).FontSize(13).TextColor(c.Theme().TextMuted)
		ui.Text(c, v.text("settings.about.desc")).FontSize(14).TextColor(c.Theme().TextMuted).Wrap().TextAlign(ui.Center).Margin(4, 0, 8)
		ui.Row(c.Key("about-links")).Gap(8).AlignItems(ui.Center).Children(func() {
			for i, link := range []struct{ key, url string }{
				{"sourceCode", "https://github.com/clip-rss/clip"},
				{"reportBug", "https://github.com/clip-rss/clip/issues"},
				{"license", "https://github.com/clip-rss/clip/blob/main/LICENSE"},
				{"changelog", ""},
			} {
				if i > 0 {
					ui.Text(c, "|").FontSize(12).TextColor(c.Theme().TextMuted)
				}
				key := "settings.about.links." + link.key
				var button ui.Element
				if link.key == "changelog" {
					button = v.settingsActionButtonSolid(c.Key(link.key), "native.viewChangelog", key).Disabled(v.settingsPage.busy).OnClick(v.openChangelog)
				} else {
					button = shellButton(c.Key(link.key), v.text(key)).OnClick(func() { v.openAboutURL(c, link.url) })
				}
				// These read as text links, not buttons, so the pointer takes
				// the link shape over them.
				button.Height(26).Padding(0).BorderWidth(0).Background(ui.Color{}).FontSize(13).
					TextColor(c.Theme().Accent).SingleLine().Cursor(ui.CursorPointer)
			}
		})
		checking := v.updater != nil && v.updater.busy && v.updater.manualCheck
		checkLabel := "settings.about.checkUpdate"
		if checking {
			checkLabel = "updater.checking"
		}
		v.settingsButton(c, v.text(checkLabel)).Margin(8, 0, 0).
			Disabled(checking || v.services.Business.System.CheckUpdateFn == nil).OnClick(v.services.Business.System.CheckForUpdates)
		ui.Text(c, v.text("settings.about.copyright")).FontSize(11).TextColor(c.Theme().TextMuted).Margin(8, 0, 0)
	})
}

func (v *runtimeView) openAboutURL(c *ui.Context, url string) {
	c.OpenURLThen(url, func(err error) {
		if err != nil {
			v.setSettingsError(err.Error())
		}
	})
}

func (v *runtimeView) openChangelog() {
	s := &v.settingsPage
	if s.busy || v.requests == nil {
		return
	}
	s.changelogOpen, s.changelogError, s.changelog = true, false, ""
	service := v.services.Business.System
	var content string
	v.settingsOperation("native.viewChangelog", func(ctx context.Context) (feedbackMessage, error) {
		var err error
		content, err = api.FetchChangelogContext(ctx, service)
		return feedbackMessage{}, err
	}, func() { s.changelog = content })
}

func (v *runtimeView) closeChangelog() {
	s := &v.settingsPage
	if s.action == "native.viewChangelog" {
		v.requests.CancelSettings()
		s.busy, s.action = false, ""
	}
	s.changelogOpen, s.changelogError, s.changelog = false, false, ""
	s.changelogOptions = nil
}

func (v *runtimeView) changelogDialog(c *ui.Context) {
	s := &v.settingsPage
	wasOpen := s.changelogOpen
	shellModalLayout(c.Key("changelog-dialog"), &s.changelogOpen, 0, func() {
		width, height := c.Size()
		ui.Column(c).Width(min(640, width-48)).Height(min(500, height-48)).Children(func() {
			ui.Row(c).FillWidth().Height(56).Shrink(0).Padding(0, 24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, v.text("settings.about.links.changelog")).FontSize(18).Bold().Grow(1)
				articleIconButton(c, clearIcon).Label(v.text("reader.lightbox.close")).OnClick(v.closeChangelog)
			})
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
			ui.Scroll(c.Key("changelog-body")).FillWidth().Grow(1).MinHeight(0).Label(v.text("native.viewChangelog")).Children(func() {
				ui.Column(c).FillWidth().Padding(20, 24).Gap(12).Children(func() {
					switch {
					case s.busy && s.action == "native.viewChangelog":
						v.loadingIndicator(c).Size(24, 24).AlignSelf(ui.Center).Role(ui.RoleStatus).Label(v.text("native.settingsWorking"))
					case s.changelogError:
						ui.Text(c, v.text("settings.about.changelogError")).TextColor(c.Theme().Danger).Wrap()
						v.settingsButton(c, v.text("native.retry")).OnClick(v.openChangelog)
					case strings.TrimSpace(s.changelog) == "":
						ui.Text(c, v.text("reader.noContent")).TextColor(c.Theme().TextMuted)
					default:
						renderAboutMarkdown(c, s.changelog, changelogPageURL, &s.changelogOptions, func(url string) {
							v.openAboutURL(c, url)
						})
					}
				})
			})
		})
	})
	if wasOpen && !s.changelogOpen {
		v.closeChangelog()
	}
}

func renderAboutMarkdown(c *ui.Context, text, baseURL string, cached **markdown.Options, openURL func(string)) {
	theme := markdown.DefaultTheme(c.Theme())
	theme.FontSize, theme.LineHeight = 14, 1.8
	theme.Headings[3].Color, theme.Headings[3].Weight = c.Theme().TextMuted, 400
	if *cached == nil {
		*cached = &markdown.Options{}
	}
	options := *cached
	options.Theme = theme
	options.OnLink = func(raw string) {
		if strings.HasPrefix(raw, "#") {
			options.Anchor = raw
			options.AnchorVersion++
		} else if url := reading.ResolveURL(raw, baseURL, false); url != "" {
			openURL(url)
		}
	}
	markdown.View(c, text, options).FillWidth()
}
