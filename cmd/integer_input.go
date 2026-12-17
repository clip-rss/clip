package main

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// shellNumberStepper draws a number field with its two step buttons joined
// inside one rounded container: [-] [value] [+]. The buttons clamp *value to
// [lo, hi]; the field in between stays editable and accepts only whole
// numbers in range, keeping the last valid value for an invalid draft.
func shellNumberStepper(c *ui.Context, key any, value *float64, lo, hi float64, label, decreaseLabel, increaseLabel string, disabled bool, onChange func()) ui.Element {
	return numberStepper(c, key, value, lo, hi, label, decreaseLabel, increaseLabel, disabled, false, onChange)
}

// settingsNumberStepper draws the same stepper as glass, for the pages that
// have taken up the appearance setting's material. Its step buttons and
// dividers blend into the pane instead of painting an opaque track.
func (v *runtimeView) settingsNumberStepper(c *ui.Context, key any, value *float64, lo, hi float64, label, decreaseLabel, increaseLabel string, disabled bool, onChange func()) ui.Element {
	group := numberStepper(c, key, value, lo, hi, label, decreaseLabel, increaseLabel, disabled, v.settingsGlass(c), onChange)
	if v.settingsGlass(c) {
		group = v.styleSettingsGlassControl(c, group)
	}
	return group
}

func numberStepper(c *ui.Context, key any, value *float64, lo, hi float64, label, decreaseLabel, increaseLabel string, disabled, glass bool, onChange func()) ui.Element {
	theme := c.Theme()
	group := ui.Row(c.Key(key)).Height(32).AlignItems(ui.Stretch).Radius(25)
	if !glass {
		group.Border(1, theme.Border).Background(theme.Surface)
	}
	group.Clip()
	if disabled {
		group.Opacity(0.5)
	}
	group.Children(func() {
		draft := ui.Local(group, "number", func() string { return strconv.Itoa(int(*value)) })
		parse := func() (int, bool) {
			n, err := strconv.Atoi(strings.TrimSpace(*draft))
			return n, err == nil && float64(n) >= lo && float64(n) <= hi
		}
		step := func(delta int) {
			n, valid := parse()
			if !valid {
				n = int(*value)
			}
			n = min(max(int(lo), n+delta), int(hi))
			changed := float64(n) != *value
			*value, *draft = float64(n), strconv.Itoa(n)
			if changed && onChange != nil {
				onChange()
			}
		}
		button := func(icon *ui.SVG, name string, delta int) {
			b := ui.ButtonBase(c).Width(32).Grow(0).AlignSelf(ui.Stretch).
				Padding(0).Label(name).Disabled(disabled)
			b.Children(func() { ui.Icon(c, icon).Size(16, 16) })
			if !disabled {
				// On glass, a translucent lift marks hover and press without
				// covering the material with an opaque track.
				hover, pressed := theme.SurfaceHover, theme.SurfacePressed
				if glass {
					hover, pressed = theme.Text.Alpha(0.08), theme.Text.Alpha(0.12)
				}
				switch {
				case b.Pressed():
					b.Background(pressed)
				case b.Hovered():
					b.Background(hover)
				}
			}
			b.OnClick(func() { step(delta) })
		}
		dividerColor := theme.Border
		if glass {
			dividerColor = theme.Text.Alpha(0.10)
		}
		divider := func() { ui.Box(c).Width(1).AlignSelf(ui.Stretch).Background(dividerColor) }

		button(minusGlyphIcon, decreaseLabel, -1)
		divider()
		ui.Box(c).Width(52).AlignSelf(ui.Stretch).Justify(ui.Center).Children(func() {
			input := ui.TextInputBase(c, draft).FillWidth().FontSize(14).TextAlign(ui.Center).
				Label(label).Range(lo, hi, *value).Step(1).Disabled(disabled)
			if _, valid := parse(); !valid {
				input.Invalid(true).TextColor(theme.Danger)
			}
			if input.Focused() {
				input.OnChange(func() {
					if n, valid := parse(); valid && float64(n) != *value {
						*value = float64(n)
						if onChange != nil {
							onChange()
						}
					}
				})
			} else if _, valid := parse(); valid {
				*draft = strconv.Itoa(int(*value))
			}
			for _, key := range []struct {
				code  ui.Key
				delta int
			}{{ui.KeyUp, 1}, {ui.KeyDown, -1}} {
				input.OnShortcut(0, key.code, func() { step(key.delta) })
			}
		})
		divider()
		button(plusGlyphIcon, increaseLabel, 1)
	})
	return group
}

// Keep the retained form's full-width numeric field while exposing its range
// and keyboard step to assistive technology. Invalid drafts remain editable
// and prevent submission instead of silently saving the last valid number.
func shellIntegerInput(c *ui.Context, value *float64, maximum int, label string) bool {
	box := ui.Box(c).FillWidth().Height(40)
	draft := ui.Local(box, "integer", func() string { return strconv.Itoa(int(*value)) })
	parse := func() (int, bool) {
		n, err := strconv.Atoi(strings.TrimSpace(*draft))
		return n, err == nil && n >= 0 && n <= maximum
	}
	box.Children(func() {
		input := ui.TextInput(c, draft).FillWidth().Height(40).Radius(8).Background(c.Theme().SurfaceHover).Label(label).Range(0, float64(maximum), *value).Step(1)
		if _, valid := parse(); !input.Focused() && valid {
			*draft = strconv.Itoa(int(*value))
		}
		input.OnChange(func() {
			if n, valid := parse(); valid {
				*value = float64(n)
			}
		})
		for _, step := range []struct {
			key   ui.Key
			delta int
		}{{ui.KeyUp, 1}, {ui.KeyDown, -1}} {
			input.OnShortcut(0, step.key, func() {
				n, valid := parse()
				if !valid {
					n = int(*value)
				}
				n = min(max(0, n+step.delta), maximum)
				*value, *draft = float64(n), strconv.Itoa(n)
			})
		}
		if _, valid := parse(); !valid {
			input.Invalid(true).BorderColor(c.Theme().Danger)
		}
	})
	_, valid := parse()
	return valid
}
