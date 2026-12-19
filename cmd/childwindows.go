package main

import (
	"cmp"
	"log"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// childWindows is owned by the UI thread. Entries are single-instance
// native windows; the settings window is never an overlay in the live app.
type childWindows struct {
	parent                   *mygo.Window
	settings, fonts, updates *mygo.Window
	remoteOPML               *mygo.Window
	fontPreview              *mygo.Window
	view                     *runtimeView
	closing                  bool
	message                  func(mygo.MessageOptions) (mygo.MessageResult, error)
}

func (v *runtimeView) openSettings() {
	if v.showSettingsWindow != nil {
		v.showSettingsWindow()
		return
	}
	v.interactions.settingsOpen = true
}

func (w *childWindows) showSettings() {
	w.view.initializeSettingsPage()
	w.open(&w.settings, "toolbar.settings", func(c *ui.Context) { w.view.nativeSettingsFields(c) })
}

func (w *childWindows) settingsMessage(options mygo.MessageOptions) (mygo.MessageResult, error) {
	options.Parent = w.settings
	if options.Parent == nil || options.Parent.IsDestroyed() {
		options.Parent = w.parent
	}
	if w.message != nil {
		return w.message(options)
	}
	return mygo.Dialog.Message(options)
}

func (w *childWindows) showFonts() {
	if w.fonts == nil || w.fonts.IsDestroyed() {
		w.view.initializeFontLibrary()
	}
	w.open(&w.fonts, "settings.fonts.title", func(c *ui.Context) {
		w.view.fontLibraryControls(c)
	})
}

func (w *childWindows) showFontPreview() {
	if w.view.fontPreview == nil || w.view.fontPreviewBusy {
		return
	}
	w.open(&w.fontPreview, "settings.fonts.preview", w.view.fontPreviewFields)
}

func (w *childWindows) showUpdates() {
	if w.view.updater != nil {
		w.open(&w.updates, "native.updateTitle", w.view.updater.render)
	}
}

func (w *childWindows) closeUpdates() {
	if w.updates != nil && !w.updates.IsDestroyed() {
		w.updates.Close()
	}
}

func (w *childWindows) showRemoteOPML() {
	w.open(&w.remoteOPML, "native.remoteOPMLTitle", w.view.remoteOPMLFields)
}

func (w *childWindows) closeRemoteOPML() {
	if w.remoteOPML != nil && !w.remoteOPML.IsDestroyed() {
		w.remoteOPML.Destroy()
	}
}

func childWindowOptions(titleKey string) mygo.WindowOptions {
	options := mygo.WindowOptions{
		Width: 680, Height: 600, MinWidth: 520, MinHeight: 420,
		TitleBarStyle: mygo.TitleBarHidden, Vibrancy: mygo.VibrancySidebar,
	}
	switch titleKey {
	case "toolbar.settings":
		// Opens at its minimum size and grows with the window; the sidebar
		// keeps its width and the settings column widens.
		options.MinWidth, options.MinHeight = 760, 480
		options.Width, options.Height = options.MinWidth, options.MinHeight
		options.DisableMinimize, options.DisableMaximize, options.DisableFullScreen = true, true, true
	case "native.remoteOPMLTitle":
		options.Width, options.Height = 600, 380
		options.MinHeight = 320
		options.DisableMinimize, options.DisableMaximize, options.DisableFullScreen = true, true, true
	case "native.updateTitle":
		options.Width, options.Height = 620, 460
		options.MinWidth, options.MaxWidth = options.Width, options.Width
		options.MinHeight, options.MaxHeight = options.Height, options.Height
		options.DisableResize, options.DisableMinimize, options.DisableMaximize, options.DisableFullScreen = true, true, true, true
		options.Modal = true
	case "settings.fonts.title", "settings.fonts.preview":
		options.DisableMinimize, options.DisableMaximize, options.DisableFullScreen = true, true, true
	}
	return options
}

func (w *childWindows) open(slot **mygo.Window, titleKey string, content func(*ui.Context)) {
	if *slot != nil && !(*slot).IsDestroyed() {
		(*slot).Restore()
		(*slot).Show()
		(*slot).Focus()
		log.Printf("native child activated: %s", titleKey)
		return
	}
	var child *mygo.Window
	var built sync.Once
	parent := w.parent
	if (titleKey == "native.remoteOPMLTitle" || titleKey == "native.updateTitle") && w.settings != nil && !w.settings.IsDestroyed() {
		parent = w.settings
	}
	if titleKey == "settings.fonts.preview" && w.fonts != nil && !w.fonts.IsDestroyed() {
		parent = w.fonts
	}
	initialTheme := w.view.shellTheme(w.view.settings.Theme, mygo.Theme.IsDark())
	options := childWindowOptions(titleKey)
	options.Title, options.Parent = w.view.text(titleKey), parent
	options.BackgroundColor = colorHex(initialTheme.Background)
	options.Content = ui.View(func(c *ui.Context) {
		built.Do(func() { log.Printf("native child view built: %s", titleKey) })
		theme := w.view.shellTheme(w.view.settings.Theme, mygo.Theme.IsDark())
		w.view.applyWindowPreferences(c, &theme)
		ui.Column(c).Fill().TabStop(false).Background(theme.Background).Children(func() {
			childWindowTitleBar(c, w.view.text(titleKey))
			childWindowContent(c, titleKey, content)
		})
		if titleKey == "settings.fonts.title" {
			w.view.renderFontFeedback(c)
		}
		c.OnWindowShortcut(0, ui.KeyEscape, func() { child.Close() })
	})
	child = mygo.NewWindow(options)
	*slot = child
	child.OnClosed(func() {
		if *slot == child {
			*slot = nil
		}
		if titleKey == "settings.fonts.title" {
			if w.fontPreview != nil && !w.fontPreview.IsDestroyed() {
				w.fontPreview.Destroy()
			}
			w.view.closeFontLibrary()
		}
		if titleKey == "toolbar.settings" {
			w.view.closeSettingsPage()
		}
		if titleKey == "native.remoteOPMLTitle" {
			w.view.closeRemoteOPML()
		}
		if titleKey == "native.updateTitle" && w.view.updater != nil && w.view.updater.busy {
			w.view.updater.cancelOperation()
		}
		if !w.closing && !parent.IsDestroyed() {
			parent.Focus()
			parent.Update(func() {})
		}
	})
	child.OnFocus(func() { child.Update(func() {}) })
	w.view.applyAppearance(child)
	log.Printf("native child ready: %s parent=%t", titleKey, child.Parent() == parent)
}

func (w *childWindows) refresh() {
	for _, entry := range []struct {
		window *mygo.Window
		title  string
	}{{w.settings, "toolbar.settings"}, {w.fonts, "settings.fonts.title"}, {w.fontPreview, "settings.fonts.preview"}, {w.updates, "native.updateTitle"}, {w.remoteOPML, "native.remoteOPMLTitle"}} {
		if entry.window == nil || entry.window.IsDestroyed() {
			continue
		}
		entry.window.SetTitle(w.view.text(entry.title))
		entry.window.SetWindowButtonsTheme(mygo.Theme.Source())
		theme := w.view.shellTheme(w.view.settings.Theme, mygo.Theme.IsDark())
		_ = entry.window.SetBackgroundColor(colorHex(theme.Background))
		entry.window.Update(func() {})
	}
}

func (w *childWindows) close() {
	w.closing = true
	for _, child := range []*mygo.Window{w.remoteOPML, w.updates, w.fontPreview, w.fonts, w.settings} {
		if child != nil && !child.IsDestroyed() {
			child.Destroy()
		}
	}
}

// childWindowTitleBar draws the title in the window's default text style: the
// system font at the theme's text size and weight, like the rest of the
// window chrome, rather than a headline treatment of its own.
func childWindowTitleBar(c *ui.Context, title string) {
	bar := c.TitleBar()
	height := cmp.Or(max(bar.Height, bar.Bottom), 32)
	ui.Row(c).FillWidth().MinHeight(height).Shrink(0).
		Padding(0, bar.Right+12, 0, bar.Left+16).AlignItems(ui.Center).
		Background(c.Theme().Surface).DragWindow().Children(func() {
		ui.Text(c, title).Grow(1).SingleLine()
	})
}

// These pages own their layout, including any scrolling body.
func childWindowContent(c *ui.Context, titleKey string, content func(*ui.Context)) {
	if titleKey == "toolbar.settings" || titleKey == "settings.fonts.title" || titleKey == "settings.fonts.preview" || titleKey == "native.updateTitle" {
		content(c)
		return
	}
	ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Padding(20, 24).Gap(12).Children(func() { content(c) })
	})
}
