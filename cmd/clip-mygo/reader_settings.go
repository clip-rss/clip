package main

import (
	"slices"
	"strconv"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) readerSettingsPopover(c *ui.Context, anchor ui.Element) {
	ui.PopoverBase(c.Key("reader-settings-popover"), anchor, &v.typographyOpen, func(panel ui.Element) {
		panel.Width(280).Padding(16).Radius(8).Background(ui.Transparent).Material(v.readerMaterial()).Border(1, c.Theme().Border)
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Text(c, v.text("reader.settings.title")).FontSize(14).FontWeight(600)
			size, line, _, _ := v.readerTypography()
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, v.text("reader.settings.fontSize")).Grow(1)
				shellButton(c, "−").Size(32, 32).Padding(0).Label(v.text("reader.settings.fontSize") + " −").Disabled(size <= 10).OnClick(func() {
					v.changeReaderSettings(func(s *store.Settings) {
						if v.interactions.focusMode {
							s.FocusFontSize = int(size) - 1
						} else {
							s.ReaderFontSize = int(size) - 1
						}
					})
				})
				ui.Text(c, strconv.Itoa(int(size))).Width(26).TextAlign(ui.Center)
				shellButton(c, "+").Size(32, 32).Padding(0).Label(v.text("reader.settings.fontSize") + " +").Disabled(size >= 32).OnClick(func() {
					v.changeReaderSettings(func(s *store.Settings) {
						if v.interactions.focusMode {
							s.FocusFontSize = int(size) + 1
						} else {
							s.ReaderFontSize = int(size) + 1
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
			ui.Text(c, v.text("reader.settings.background"))
			background := v.settings.ReaderBackground
			if v.interactions.focusMode {
				background = v.settings.FocusBackground
			}
			backgroundValues := []string{"default", "light", "dark"}
			backgroundSelected := slices.Index(backgroundValues, background)
			v.readerSettingsSegment(c.Key("background"), "reader.settings.background", &backgroundSelected,
				v.text("reader.background.default"), v.text("reader.background.light"), v.text("reader.background.dark")).OnChange(func() {
				v.changeReaderSettings(func(s *store.Settings) {
					if v.interactions.focusMode {
						s.FocusBackground = backgroundValues[backgroundSelected]
					} else {
						s.ReaderBackground = backgroundValues[backgroundSelected]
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
	button := ui.ButtonBase(c).FillWidth().MinWidth(0).Height(32).Padding(4, 10).Gap(8).
		Radius(shellButtonRadius).Background(c.Theme().Surface).Border(1, c.Theme().Border).
		TextColor(c.Theme().Text).Label(v.text("reader.settings.chooseFont")).Tooltip(label).Transition(shellColorMotion())
	if button.Hovered() {
		button.Background(c.Theme().SurfaceHover)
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
				if m.Item(font.id).Checked(family == font.id).Chosen() {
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
	return v.shellSegmented(c, selected, labels...).AlignSelf(ui.Start).FontSize(13).Label(v.text(key))
}

func (v *runtimeView) changeReaderSettings(change func(*store.Settings)) {
	if v.services == nil {
		return
	}
	v.updateAppearance(change)
	v.readerReflow = true
}
