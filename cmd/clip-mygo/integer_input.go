package main

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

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
