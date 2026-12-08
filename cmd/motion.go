package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Apply the profile's accessibility switches before building any window's
// content. Keep keyboard navigation intact when hiding its visual ring, and
// let the desktop's high-contrast preference retain a visible focus target.
func (v *runtimeView) applyWindowPreferences(c *ui.Context, theme *ui.Theme) {
	if v.settings.ReduceMotion {
		c.DisableAnimations()
	}
	if !v.settings.ShowFocusIndicator && !c.Preferences().HighContrast {
		theme.Focus = ui.Transparent
	}
	c.SetTheme(theme)
}

func (v *runtimeView) reduceMotion(c *ui.Context) bool {
	return v.settings.ReduceMotion || c.Preferences().ReduceMotion
}

func (v *runtimeView) loadingIndicator(c *ui.Context) ui.Element {
	// Spinner paints on its own clock, outside the transition engine. Use a
	// steady status icon when either the profile or desktop reduces motion.
	if v.reduceMotion(c) {
		return ui.Icon(c, refreshIcon).Busy(true)
	}
	return ui.Spinner(c)
}

// The transition engine honors the host's Reduce Motion preference and makes
// exiting nodes inert, so an animation cannot keep stale controls clickable.
func shellColorMotion() ui.ElementTransition {
	return ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond, Ease: ui.EaseOut}
}

func shellFadeMotion() ui.ElementTransition {
	return ui.ElementTransition{
		Duration: 120 * time.Millisecond, Ease: ui.EaseOut,
		Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0},
	}
}

func shellMenuOptions(c *ui.Context) ui.PopoverMenuButtonOptions {
	theme := c.Theme()
	return ui.PopoverMenuButtonOptions{
		Panel: func(panel ui.Element) {
			panel.MinWidth(140).Padding(4).Radius(8).Background(theme.Background).Border(1, theme.Border).Transition(shellFadeMotion())
		},
		Item: func(item ui.Element) {
			item.Height(32).Padding(0, 10).Radius(8).FontSize(14).TextColor(theme.Text).Background(ui.Transparent).Transition(shellColorMotion())
			if item.IsDisabled() {
				item.TextColor(theme.TextMuted)
			} else if item.Highlighted() {
				item.Background(theme.Surface)
			}
		},
	}
}

func shellEndMenuOptions(c *ui.Context) ui.PopoverMenuButtonOptions {
	options := shellMenuOptions(c)
	options.At, options.Self = ui.AnchorBottomEnd, ui.AnchorTopEnd
	return options
}

func shellModal(c *ui.Context, open *bool, content func()) {
	shellModalLayout(c, open, 20, content)
}

func shellModalLayout(c *ui.Context, open *bool, padding float32, content func()) {
	ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		// Preserve entered values on an accidental outside click. Escape and
		// explicit close/cancel actions retain the dialog base's focus handling.
		if backdrop.Clicked() {
			*open = true
		}
		backdrop.Background(ui.RGBA(0, 0, 0, 0.4)).Transition(ui.ElementTransition{
			Duration: 150 * time.Millisecond, Ease: ui.EaseOut,
			Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0},
		})
		theme := c.Theme()
		width, height := c.Size()
		panel.Padding(padding).Gap(12).Radius(12).Background(theme.Background).
			MaxWidth(width-40).MaxHeight(height-40).Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.18)).
			Transition(ui.ElementTransition{
				Duration: 150 * time.Millisecond, Ease: ui.EaseOut,
				Enter: &ui.Motion{Opacity: 0, Scale: 0.96}, Exit: &ui.Motion{Opacity: 0, Scale: 0.96},
			})
		content()
	})
}
