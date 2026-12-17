package main

import (
	"slices"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) readerSettingsPopover(c *ui.Context, anchor ui.Element) {
	ui.PopoverBase(c.Key("reader-settings-popover"), anchor, &v.typographyOpen, func(panel ui.Element) {
		panel.Width(280).Padding(16).Radius(8).Background(ui.Transparent).Material(v.readerMaterial()).Border(1, c.Theme().Border)
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Text(c, v.text("reader.settings.title")).FontSize(14).FontWeight(600)
			size, line, _, _ := v.readerTypography()
			number := float64(size)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, v.text("reader.settings.fontSize")).Grow(1)
				v.settingsNumberStepper(c, "reader-font-size", &number, 10, 32,
					v.text("reader.settings.fontSize"),
					v.text("native.decrease"), v.text("native.increase"), false, func() {
						v.changeReaderSettings(func(s *store.Settings) {
							if v.interactions.focusMode {
								s.FocusFontSize = int(number)
							} else {
								s.ReaderFontSize = int(number)
							}
						})
					})
			})
			ui.Text(c, v.text("reader.settings.font"))
			v.readerFontMenu(c.Key("font-menu"))
			ui.Text(c, v.text("reader.settings.lineHeight"))
			lineValues := []float64{1.5, 1.8, 2}
			lineSelected := slices.Index([]float32{1.5, 1.8, 2}, line)
			v.readerSettingsSegment(c.Key("line-height"), "reader.settings.lineHeight", &lineSelected,
				v.text("reader.lineHeight.compact"), v.text("reader.lineHeight.moderate"), v.text("reader.lineHeight.loose")).OnChange(func() {
				v.changeReaderSettings(func(s *store.Settings) {
					if v.interactions.focusMode {
						s.FocusLineHeight = lineValues[lineSelected]
					} else {
						s.ReaderLineHeight = lineValues[lineSelected]
					}
				})
			})
			ui.Text(c, v.text("reader.settings.width"))
			width := v.settings.ReaderWidth
			if v.interactions.focusMode {
				width = v.settings.FocusWidth
			}
			widthValues := []string{"640", "800", "full"}
			widthSelected := slices.Index(widthValues, width)
			v.readerSettingsSegment(c.Key("width"), "reader.settings.width", &widthSelected,
				v.text("reader.width.narrow"), v.text("reader.width.wide"), v.text("reader.width.full")).OnChange(func() {
				v.changeReaderSettings(func(s *store.Settings) {
					if v.interactions.focusMode {
						s.FocusWidth = widthValues[widthSelected]
					} else {
						s.ReaderWidth = widthValues[widthSelected]
					}
				})
			})
		})
	})
}

func (v *runtimeView) readerFontMenu(c *ui.Context) {
	family := v.settings.ReaderFontFamily
	if v.interactions.focusMode {
		family = v.settings.FocusFontFamily
	}
	presets := []string{"sans", "serif", "mono"}
	label := family
	if slices.Contains(presets, family) {
		label = v.text("reader.font." + family)
	}
	for _, font := range v.readerFonts {
		if font.id == family {
			label = font.displayName()
			break
		}
	}
	theme := c.Theme()
	glass := v.settingsGlass(c)
	button := ui.ButtonBase(c).FillWidth().MinWidth(0).Height(32).Padding(4, 10).Gap(8).
		Radius(shellButtonRadius).Background(theme.Surface).Border(1, theme.Border).
		TextColor(theme.Text).Label(v.text("reader.settings.chooseFont")).Tooltip(label).Transition(shellColorMotion())
	if glass {
		button = v.styleSettingsGlassControl(c, button)
	}
	if button.Hovered() {
		if glass {
			// A translucent lift marks hover without hiding the material.
			button.Background(theme.Text.Alpha(0.08))
		} else {
			button.Background(theme.SurfaceHover)
		}
	}
	button.Children(func() {
		ui.Text(c, label).SingleLine().Grow(1).MinWidth(0)
		ui.Icon(c, arrowDownIcon).Size(14, 14).Shrink(0)
	})
	button.PopoverMenuButton(func(m *ui.Menu) {
		for _, id := range presets {
			if m.Item(v.text("reader.font." + id)).Checked(family == id).Chosen() {
				v.chooseReaderFont(id)
			}
		}
		if len(v.readerFonts) > 0 {
			m.Separator()
			for _, font := range v.readerFonts {
				if m.Item(font.displayName()).Checked(family == font.id).Chosen() {
					v.chooseReaderFont(font.id)
				}
			}
		}
		m.Separator()
		if m.Item(v.text("reader.settings.fontNew")).Disabled(v.showFontWindow == nil).Chosen() {
			v.typographyOpen = false
			if v.showFontWindow != nil {
				v.showFontWindow()
			}
		}
	}, shellMenuOptions(c))
}

func (v *runtimeView) readerSettingsSegment(c *ui.Context, key string, selected *int, labels ...string) ui.Element {
	return v.shellSegmented(c, selected, c.Theme().Space(3), labels...).AlignSelf(ui.Start).FontSize(13).Label(v.text(key))
}

func (v *runtimeView) changeReaderSettings(change func(*store.Settings)) {
	if v.services == nil {
		return
	}
	v.updateAppearance(change)
	v.readerReflow = true
}
