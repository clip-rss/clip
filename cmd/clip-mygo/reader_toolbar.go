package main

import (
	"time"

	"github.com/clip-rss/clip/internal/reading"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

var fullTextIcon = shellSVG(`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z M14 2v6h6 M8 13h8 M8 17h8"/>`)
var typographyIcon = shellSVG(`<path d="m3 19 6-14 6 14M5 15h8M17 9h6M20 9v10"/>`)
var returnIcon = shellSVG(`<path d="m9 14-4-4 4-4M5 10h9a5 5 0 0 1 0 10h-3"/>`)

const (
	readerToolbarHeight    float32 = 56
	readerToolbarButtonGap float32 = 2
)

// readerToolbar groups the article actions, application settings and search on the left.
// It no longer repeats the article title. In focus mode it doubles as the
// window drag strip below the native title bar; otherwise its glass stays
// sticky inside the article scroller so it samples the text beneath.
func (v *runtimeView) readerToolbar(c *ui.Context) ui.Element {
	item := v.selected
	material := readerGlass()
	material.Interactive = false
	left, right := float32(16), float32(12)
	insetRight, insetLeft := v.columnToolbarInsets(c, "reader")
	left += insetLeft
	right += insetRight
	bar := ui.Row(c.Key("reader-toolbar")).FillWidth().Height(readerToolbarHeight).Shrink(0).Padding(0, right, 0, left).
		AlignItems(ui.Center).Gap(2).Background(ui.Transparent).
		BorderWidth(0, 0, 1).BorderColor(c.Theme().Border).Role(ui.RoleToolbar).Label(v.text("native.readerActions")).DragWindow()
	// As in the article list, the glass overhangs and is clipped back to the
	// toolbar so its edge treatment does not draw along the seam with the
	// next column or curl into hairlines at the toolbar's ends.
	bar.Children(func() {
		toolbarGlass(c, v.glassMaterial(material))
	})
	// A sticky toolbar's own bounds are not settled when it builds, so take
	// the column width from the reader scroller of the previous frame; the
	// split widths give the first frame's estimate.
	column, _ := c.Size()
	// measured reports whether the width above came from the reader scroller
	// rather than the whole-window fallback used by standalone renders.
	measured := true
	if v.interactions.focusMode {
		column -= c.TitleBar().Left + c.TitleBar().Right
	} else if v.readerWidth > 0 {
		column = v.readerWidth
	} else if v.sidebar > 0 || v.list > 0 {
		if !v.state.SidebarCollapsed {
			column -= max(sidebarMinWidth, v.sidebar) + 1
		}
		column -= max(listMinWidth, v.list) + 1
	}
	if column <= 0 {
		// The pane is rendered without the surrounding columns (standalone
		// review rendering): it then takes the whole window.
		column, _ = c.Size()
		measured = false
	}
	if column < 260 {
		// Trim the leading inset before dropping controls: at minimum the
		// reader column is barely wider than its buttons.
		left = max(8, insetLeft+8)
		bar.Padding(0, right, 0, left)
	}
	usable := column - left - right
	compact := usable < 450
	// Keep the star and typography buttons until only the overflow fits.
	narrow := usable < 3*toolbarButtonSize+2*readerToolbarButtonGap
	inlineSearch := usable >= 4*toolbarButtonSize+3*readerToolbarButtonGap
	inlineSettings := usable >= 5*toolbarButtonSize+4*readerToolbarButtonGap
	fitSettingsAndSearch := measured && usable >= 2*toolbarButtonSize+readerToolbarButtonGap
	var settingsButton, searchButton ui.Element
	action := func(key string, icon *ui.SVG, highlighted bool) ui.Element {
		return readerToolbarButton(c.Key(key), icon, highlighted).Label(v.text(key)).Tooltip(v.text(key))
	}
	readKey := "reader.toolbar.markRead"
	if item != nil && item.IsRead {
		readKey = "reader.toolbar.markUnread"
	}
	mode, fullKey := "done", "reader.fullText.done"
	if item != nil {
		mode = reading.FullTextMode(item.Content, item.FullContent, v.fullLoading, v.showSummary)
		fullKey = "reader.fullText." + map[string]string{"fetch": "fetch", "fetching": "fetching", "done": "done", "full": "showSummary", "summary": "showFull"}[mode]
	}
	focusKey := "toolbar.focusMode"
	if v.interactions.focusMode {
		focusKey = "focus.exit"
	}
	// actionMenu serves the compact and narrow shapes; the narrow one also
	// carries the search entry because there is no room for its button.
	actionMenu := func(includeSearch, includeSettings bool) func(m *ui.Menu) {
		return func(m *ui.Menu) {
			if item == nil {
				if includeSearch && m.Item(v.text("native.search")).Chosen() {
					v.interactions.searchOpen = true
				}
				return
			}
			if includeSettings && m.Item(v.text("toolbar.settings")).Chosen() {
				v.openSettings()
			}
			if includeSearch && m.Item(v.text("native.search")).Chosen() {
				v.interactions.searchOpen = true
			}
			if len(v.reader.returns) > 0 && m.Item(v.text("reader.toolbar.backToPosition")).Chosen() {
				v.returnReaderPosition()
			}
			if m.Item(v.text(readKey)).Chosen() {
				v.markArticle(item.ID, !item.IsRead)
			}
			if m.Item(v.text("note.title")).Checked(v.noteOpen).Chosen() {
				v.toggleNote()
			}
			if m.Item(v.text("reader.toolbar.openInBrowser")).Disabled(reading.BaseURL(item.URL) == "").Chosen() {
				v.openReaderOriginal(c)
			}
			if m.Item(v.text(fullKey)).Disabled(mode == "fetching" || mode == "done").Chosen() {
				v.fullTextAction()
			}
			if m.Item(v.text(focusKey)).Chosen() {
				v.toggleFocus()
			}
		}
	}
	bar.Children(func() {
		if item == nil && v.interactions.focusMode {
			return
		}
		v.readerToolbarGroup(c.Key("reader-actions"), func() {
			if item == nil {
				if fitSettingsAndSearch {
					v.readerAppSettings(c)
				}
				searchButton = v.readerSearchToggle(c)
				return
			}
			if narrow {
				standalone := fitSettingsAndSearch && !v.interactions.focusMode
				if standalone {
					v.readerAppSettings(c)
				}
				searchButton = action("native.readerActions", moreIcon, false).PopoverMenuButton(actionMenu(true, !standalone && !v.interactions.focusMode), shellEndMenuOptions(c))
				return
			}
			if len(v.reader.returns) > 0 && !compact {
				action("reader.toolbar.backToPosition", returnIcon, false).OnClick(v.returnReaderPosition)
			}
			if !compact {
				action(readKey, checkIcon, false).OnClick(func() { v.markArticle(item.ID, !item.IsRead) })
			}
			starKey, star := "reader.toolbar.star", starOutlineIcon
			if item.IsStarred {
				starKey, star = "reader.toolbar.unstar", starIcon
			}
			action(starKey, star, item.IsStarred).OnClick(func() { v.toggleArticleStar(item.ID) })
			if !compact {
				action("note.title", noteIcon, v.noteOpen || item.Note != "").AccessSelected(v.noteOpen).OnClick(v.toggleNote)
				action("reader.toolbar.openInBrowser", externalIcon, false).Disabled(reading.BaseURL(item.URL) == "").OnClick(func() { v.openReaderOriginal(c) })
				action(fullKey, fullTextIcon, mode == "full").AccessSelected(mode == "full").Disabled(mode == "fetching" || mode == "done").OnClick(v.fullTextAction)
			}
			settingsButton = action("reader.settings.title", typographyIcon, v.typographyOpen).OnClick(func() { v.typographyOpen = !v.typographyOpen })
			if !compact {
				action(focusKey, focusIcon, false).OnClick(v.toggleFocus)
			} else {
				more := action("native.readerActions", moreIcon, false).PopoverMenuButton(
					actionMenu(!inlineSearch && !v.interactions.focusMode, !inlineSettings && !v.interactions.focusMode), shellEndMenuOptions(c))
				if !inlineSearch && !v.interactions.focusMode {
					searchButton = more
				}
			}
			if inlineSearch && !v.interactions.focusMode {
				if inlineSettings {
					v.readerAppSettings(c)
				}
				searchButton = v.readerSearchToggle(c)
			}
		})
	})
	if settingsButton.Valid() {
		v.readerSettingsPopover(c, settingsButton)
	}
	if searchButton.Valid() {
		v.readerSearchPanel(c, searchButton)
	}
	return bar
}

func (v *runtimeView) readerToolbarGroup(c *ui.Context, build func()) {
	group := glass.NewGroup(c)
	material := readerGlass()
	group.Style, group.Clarity = material.Style, material.Clarity
	group.Radius = shellButtonRadius
	surface := styleShellGlassSurface(c, group.Element).Height(toolbarButtonSize).Shrink(0)
	if !v.settings.LiquidGlass || c.Preferences().ReduceTransparency {
		surface.Material(readerSolidSurface{})
	}
	surface.Children(func() {
		group.Pane(ui.Row(c).Height(toolbarButtonSize).AlignItems(ui.Center).Gap(readerToolbarButtonGap)).Children(build)
	})
}

func readerToolbarButton(c *ui.Context, icon *ui.SVG, highlighted bool) ui.Element {
	return readerToolbarButtonBase(c, highlighted).Children(func() {
		ui.Icon(c, icon).Size(16, 16)
	})
}

func readerToolbarButtonBase(c *ui.Context, highlighted bool) ui.Element {
	button := toolbarButtonBase(c).Size(toolbarButtonSize, toolbarButtonSize).
		Radius(shellButtonRadius).Transition(shellColorMotion())
	if highlighted || button.Hovered() {
		button.TextColor(c.Theme().Text).Background(c.Theme().Text.Alpha(0.08))
	}
	return shellButtonMotion(button, shellPressScale)
}

// readerAppSettings sits immediately before search in the reader toolbar
// so it stays reachable when the sidebar collapses. Focus mode hides both.
func (v *runtimeView) readerAppSettings(c *ui.Context) ui.Element {
	label := v.text("toolbar.settings")
	button := readerToolbarButtonBase(c.Key("settings-trigger"), v.interactions.settingsOpen).
		Bind(&v.interactions.settingsTrigger).
		Label(label).Tooltip(label).OnClick(v.openSettings)
	updateAvailable := v.updater != nil && v.updater.updateAvailable
	if updateAvailable {
		message := v.text("updater.updateAvailable")
		button.Description(message).Tooltip(label + " · " + message)
	}
	return button.Children(func() {
		if updateAvailable && !v.reduceMotion(c) {
			color := c.Theme().TextMuted
			if v.interactions.settingsOpen || button.Hovered() {
				color = c.Theme().Text
			}
			ui.Box(c).Size(16, 16).Draw(func(p *ui.Painter, bounds ui.Rect) {
				const period = 4 * time.Second
				angle := 360 * float32(p.Now().UnixNano()%int64(period)) / float32(period)
				p.Transform(ui.Rotation(angle), bounds.X+bounds.W/2, bounds.Y+bounds.H/2, func() {
					p.Icon(settingsIcon, bounds, color)
				})
				p.AnimationFrameRate(30)
			})
		} else {
			ui.Icon(c, settingsIcon).Size(16, 16)
		}
		if updateAvailable {
			ui.Box(c).Absolute().Top(3).Right(3).Size(7, 7).Radius(3.5).Background(c.Theme().Danger).PassThrough()
		}
	})
}

func (v *runtimeView) openReaderOriginal(c *ui.Context) {
	if v.selected == nil || reading.BaseURL(v.selected.URL) == "" {
		return
	}
	c.OpenURLThen(v.selected.URL, func(err error) {
		if err != nil {
			v.status = err.Error()
		}
	})
}
