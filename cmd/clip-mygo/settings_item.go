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
	ui.Column(c.Key(key)).FillWidth().Gap(6).Children(func() {
		ui.Row(c.Key("row")).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Text(c.Key("label"), v.text(key)).FontWeight(500).Grow(1).MinWidth(0).Wrap()
			ui.Row(c.Key("controls")).Width(240).MinWidth(120).Shrink(1).Gap(8).Justify(ui.End).AlignItems(ui.Center).Children(func() { control(c) })
		})
		if description != "" {
			ui.Text(c.Key("description"), v.text(description)).FillWidth().FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
		}
	})
}

func (v *runtimeView) settingsChoice(c *ui.Context, key, description, value string, values []string, prefix string, change func(string)) {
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
	v.settingsItem(c, key, description, func(c *ui.Context) {
		ui.MenuButton(c.Key("choice"), selected, func(m *ui.Menu) {
			for i, label := range labels {
				if m.Item(label).Checked(values[i] == value).Chosen() {
					change(values[i])
				}
			}
		}).Radius(shellButtonRadius).Shrink(1).MinWidth(0).Label(v.text(key)).Tooltip(selected)
	})
}

func (v *runtimeView) settingsFontLabel(id string) string {
	switch id {
	case "sans", "serif", "mono":
		return v.text("reader.font." + id)
	}
	for _, font := range v.readerFonts {
		if font.id == id {
			return font.family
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
