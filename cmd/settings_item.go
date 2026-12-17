package main

import (
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

// settingsRows lays out setting items with a thin divider between each, matching
// the retained settings rows.
func settingsRows(c *ui.Context, items ...func(*ui.Context)) {
	for i, item := range items {
		if i > 0 {
			ui.Divider(c)
		}
		item(c)
	}
}

// settingsItem keeps the label and control together, with optional help text.
func (v *runtimeView) settingsItem(c *ui.Context, key, description string, control func(*ui.Context)) {
	v.settingsItemExtra(c, key, description, nil, control)
}

// settingsItemExtra is settingsItem with extra drawn directly after the label,
// such as a help icon; the label then takes its natural width so extra follows
// the words instead of the right edge of the label area.
func (v *runtimeView) settingsItemExtra(c *ui.Context, key, description string, extra func(*ui.Context), control func(*ui.Context)) {
	ui.Column(c.Key(key)).FillWidth().Gap(6).Children(func() {
		ui.Row(c.Key("row")).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			if extra == nil {
				ui.Text(c.Key("label"), v.text(key)).FontWeight(500).Grow(1).MinWidth(0).Wrap()
			} else {
				ui.Row(c.Key("label-row")).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c.Key("label"), v.text(key)).FontWeight(500).MinWidth(0).Shrink(1).Wrap()
					extra(c)
				})
			}
			ui.Row(c.Key("controls")).Width(240).MinWidth(120).Shrink(1).Gap(8).Justify(ui.End).AlignItems(ui.Center).Children(func() { control(c) })
		})
		if description != "" {
			ui.Text(c.Key("description"), v.text(description)).FillWidth().FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
		}
	})
}

// settingsHelp draws a help icon and its popover. The popover shows while the
// pointer rests on the icon or the panel; an Escape dismissal holds until the
// pointer leaves the icon.
func (v *runtimeView) settingsHelp(c *ui.Context, open, dismissed *bool, text string) {
	icon := ui.Icon(c.Key("help"), questionMarkIcon).Width(15).Height(15).Shrink(0).TextColor(c.Theme().TextMuted).Label(v.text("native.menuHelp"))
	hovered := icon.Hovered()
	if !hovered {
		*dismissed = false
	}
	wasOpen := *open
	panel := ui.PopoverBase(c.Key("help-popover"), icon, open, func(panel ui.Element) {
		panel.Width(280).Padding(8, 10).Radius(8).Background(c.Theme().Background).Border(1, c.Theme().Border).Selectable()
		ui.Text(c, text).FontSize(12).LineHeight(1.5).Wrap().TextColor(c.Theme().Text)
	})
	if panel.Dismissed() {
		*dismissed = true
	}
	// Keep the panel while the pointer moves from the icon onto it.
	*open = !*dismissed && (hovered || panel.Hovered())
	if *open != wasOpen {
		c.Invalidate()
	}
}

// settingsChoice draws the choice menu in glass when the appearance setting
// allows it, on every settings page.
func (v *runtimeView) settingsChoice(c *ui.Context, key, description, value string, values []string, prefix string, change func(string)) {
	v.settingsChoiceStyled(c, key, description, value, values, prefix, nil, v.settingsGlass(c), change)
}

// settingsChoiceExtra is settingsChoice with extra drawn after its label, as
// settingsItemExtra does.
func (v *runtimeView) settingsChoiceExtra(c *ui.Context, key, description, value string, values []string, prefix string, extra func(*ui.Context), change func(string)) {
	v.settingsChoiceStyled(c, key, description, value, values, prefix, extra, v.settingsGlass(c), change)
}

func (v *runtimeView) settingsChoiceStyled(c *ui.Context, key, description, value string, values []string, prefix string, extra func(*ui.Context), glass bool, change func(string)) {
	labels := make([]string, len(values))
	selected := value
	for i, item := range values {
		label := item
		if prefix != "" {
			label = v.text(prefix + item)
		}
		if key == "settings.general.language" {
			label = map[string]string{"zh": "简体中文", "zh-TW": "繁體中文", "en": "English"}[item]
		}
		if key == "settings.ai.language" {
			if name := map[string]string{
				"follow": v.text("settings.ai.languageFollow"),
				"zh-CN":  "简体中文",
				"zh-TW":  "繁體中文",
				"en":     "English",
			}[item]; name != "" {
				label = name
			}
		}
		if key == "reader.settings.font" {
			label = v.settingsFontLabel(item)
		}
		if key == "reader.settings.lineHeight" {
			if name := map[string]string{"1.5": "compact", "1.8": "moderate", "2.0": "loose"}[item]; name != "" {
				label = v.text("reader.lineHeight." + name)
			}
		}
		labels[i] = label
		if item == value {
			selected = label
		}
	}
	v.settingsItemExtra(c, key, description, extra, func(c *ui.Context) {
		button := ui.MenuButton(c.Key("choice"), selected, func(m *ui.Menu) {
			for i, label := range labels {
				if m.Item(label).Checked(values[i] == value).Chosen() {
					change(values[i])
				}
			}
		}).Radius(shellButtonRadius).Shrink(1).MinWidth(0).Label(v.text(key)).Tooltip(selected)
		if glass {
			v.styleSettingsGlassControl(c, button)
		}
	})
}

func (v *runtimeView) settingsFontLabel(id string) string {
	switch id {
	case "sans", "serif", "mono":
		return v.text("reader.font." + id)
	}
	for _, font := range v.readerFonts {
		if font.id == id {
			return font.displayName()
		}
	}
	return id
}

// settingsAccent shows the accent color choices as circular swatches. The
// first entry is the retained blue default.
func (v *runtimeView) settingsAccent(c *ui.Context) {
	selected := accentPreference(v.settings.AccentColor)
	v.settingsItem(c, "settings.theme.accent", "settings.theme.accentDesc", func(c *ui.Context) {
		ui.Row(c.Key("accent-colors")).Role(ui.RoleRadioGroup).Label(v.text("settings.theme.accent")).
			Gap(6).AlignItems(ui.Center).Children(func() {
			for _, choice := range accentPalette {
				name := v.text("settings.theme.accentColor." + choice.id)
				active := choice.id == selected
				button := ui.ButtonBase(c.Key("accent-"+choice.id)).Size(24, 24).Padding(0).Radius(shellButtonRadius).
					Background(accentColors(choice.id, c.Theme().Dark)).Border(2, ui.Transparent).Transition(shellColorMotion()).
					Role(ui.RoleRadio).AccessSelected(active).Label(name)
				if active {
					button.Border(2, c.Theme().Text)
				} else if button.Hovered() {
					button.Border(2, c.Theme().TextMuted)
				}
				button.OnClick(func() {
					v.updateAppearance(func(s *store.Settings) { s.AccentColor = choice.id })
				})
			}
		})
	})
}

func (v *runtimeView) settingsToggle(c *ui.Context, key, description string, value bool, change func(bool)) {
	v.settingsItem(c, key, description, func(c *ui.Context) {
		ui.Switch(c, &value).Label(v.text(key)).OnChange(func() { change(value) })
	})
}
