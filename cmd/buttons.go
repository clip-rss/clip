package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// MyGo clamps the radius to half the shorter side: square buttons become
// circles and text buttons become capsules, including after resizing.
const shellButtonRadius float32 = 25

func shellButton(c *ui.Context, label string) ui.Element {
	return ui.Button(c, label).Radius(shellButtonRadius)
}

func shellPrimaryButton(c *ui.Context, label string) ui.Element {
	return ui.PrimaryButton(c, label).Radius(shellButtonRadius)
}

// shellGlassEdge returns the hairline and drop shadow that lift a glass
// button off busy content. The material itself casts no shadow, as AppKit's
// glass does not; the element's shadow paints under the material, so the
// glass still samples the backdrop. The border paints over the shader's rim
// and is kept faint so the two do not fight.
func shellGlassEdge(c *ui.Context) (border, shadow ui.Color) {
	border, shadow = c.Theme().Text.Alpha(0.10), ui.RGBA(0, 0, 0, 0.10)
	if c.Theme().Dark {
		border, shadow = ui.RGBA(255, 255, 255, 0.14), ui.RGBA(0, 0, 0, 0.35)
	}
	return border, shadow
}

func (v *runtimeView) shellGlassButton(c *ui.Context, label string) ui.Element {
	return styleShellGlassButton(c, ui.Button(c, label), v.readerMaterial())
}

// settingsGlass reports whether themeable controls draw in glass. The
// appearance setting drives it, and Reduce Transparency keeps the theme's own
// surfaces. Settings pages and the reader's reading-settings popover share it.
func (v *runtimeView) settingsGlass(c *ui.Context) bool {
	return v.settings.LiquidGlass && !c.Preferences().ReduceTransparency
}

// styleSettingsGlassControl turns a themed control into a pane of glass: it
// loses its own fill so the material is not hidden, and takes the same faint
// rim and drop shadow as the shell's other glass controls. Layout, text and
// the pointer's hover and press stay with the control.
func (v *runtimeView) styleSettingsGlassControl(c *ui.Context, control ui.Element) ui.Element {
	return styleShellGlassSurface(c, control.Background(ui.Transparent)).Material(v.readerMaterial())
}

// settingsButtonTone picks the face of a settings-page button: the theme's
// regular button, the accent color for a page's main action, or the danger
// color for a destructive one.
type settingsButtonTone uint8

const (
	settingsToneDefault settingsButtonTone = iota
	settingsToneAccent
	settingsToneDanger
)

// settingsButton draws a settings-page button: glass when the appearance
// preference allows it, otherwise the theme's regular button.
func (v *runtimeView) settingsButton(c *ui.Context, label string) ui.Element {
	return v.settingsToneButton(c, label, settingsToneDefault)
}

// settingsAccentButton draws a settings-page button filled with the theme's
// accent color, for a page's main action and the inline confirm strips.
func (v *runtimeView) settingsAccentButton(c *ui.Context, label string) ui.Element {
	return v.settingsToneButton(c, label, settingsToneAccent)
}

// settingsDangerButton draws a settings-page button whose label takes the
// theme's danger color, for a destructive action. The face stays the regular
// button: only the text carries the danger color.
func (v *runtimeView) settingsDangerButton(c *ui.Context, label string) ui.Element {
	return v.settingsToneButton(c, label, settingsToneDanger)
}

func (v *runtimeView) settingsToneButton(c *ui.Context, label string, tone settingsButtonTone) ui.Element {
	theme := c.Theme()
	if tone == settingsToneDanger {
		button := v.settingsButton(c, label)
		if !button.IsDisabled() {
			button.TextColor(theme.Danger)
		}
		return button
	}
	if tone == settingsToneDefault {
		if v.settingsGlass(c) {
			return v.shellGlassButton(c, label)
		}
		return shellButton(c, label)
	}
	if v.settingsGlass(c) {
		// An active window's primary button has no border of its own; the glass
		// rim would make the button 2 DIP larger, so it comes out of the
		// padding and the layout keeps its size when the material changes.
		return v.shellGlassButton(c, label).TextColor(theme.AccentText).
			Material(v.tintedButtonMaterial(theme.Accent)).
			Padding(theme.Space(1.5)-1, theme.Space(3.5)-1)
	}
	return shellFilledButton(c, label, theme.Accent, theme.AccentText)
}

// shellFilledButton is the solid counterpart of the accent-tinted glass
// button: the theme's primary button face in the accent color, with the same
// hover and pressed shades the theme gives its accent.
func shellFilledButton(c *ui.Context, label string, fill, text ui.Color) ui.Element {
	theme := c.Theme()
	button := ui.PrimaryButton(c, label).Radius(shellButtonRadius).Background(fill).TextColor(text).
		Transition(shellColorMotion())
	if button.IsDisabled() {
		return button
	}
	switch {
	case button.Pressed():
		button.Background(fill.Mix(theme.Text, 0.2))
	case button.Hovered():
		button.Background(fill.Mix(theme.Text, 0.12))
	}
	return button
}

func styleShellGlassButton(c *ui.Context, button ui.Element, material ui.Material) ui.Element {
	button = styleShellGlassSurface(c, button).Transition(shellColorMotion()).Material(material)
	return shellButtonMotion(button, shellPressScale)
}

func styleShellGlassSurface(c *ui.Context, surface ui.Element) ui.Element {
	border, shadow := shellGlassEdge(c)
	surface.Radius(shellButtonRadius).Border(0, ui.Transparent)
	// Increase Contrast already lights the rim and borders opaque glass.
	if !c.Preferences().HighContrast {
		surface.Border(1, border)
	}
	return surface.Shadow(0, 1, 4, 0, shadow)
}

func (v *runtimeView) shellGlassPrimaryButton(c *ui.Context, label string) ui.Element {
	return v.shellGlassButton(c, label).TextColor(c.Theme().AccentText).
		Material(v.tintedButtonMaterial(c.Theme().Accent))
}

// shellPressScale is the slight enlargement a pressed button gets. Hovering
// changes only colors, so a pointer passing over a control no longer moves it.
const shellPressScale float32 = 1.05

func shellButtonMotion(button ui.Element, pressScale float32) ui.Element {
	scale := float32(1)
	if !button.IsDisabled() && button.Pressed() {
		scale = pressScale
	}
	// Scaling keeps the layout and neighboring controls in place. Animate
	// honors both the desktop preference and the application's Reduce Motion.
	scale = button.Animate("press-scale", scale, 120*time.Millisecond)
	return button.Scale(scale, scale)
}

func (v *runtimeView) shellSegmented(c *ui.Context, selected *int, horizontalPadding float32, labels ...string) ui.Element {
	theme := c.Theme()
	glassEnabled := v.settings.LiquidGlass && !c.Preferences().ReduceTransparency
	parts := ui.SegmentedBase(c, selected, len(labels))
	track := parts.Track.AlignItems(ui.Stretch).Padding(theme.Space(0.5)).Gap(theme.Space(0.5)).
		Radius(shellButtonRadius)
	if glassEnabled {
		// Match the settings window's glass controls: the track gives up its
		// own fill and takes the shared rim, shadow and material.
		track = v.styleSettingsGlassControl(c, track)
	} else {
		track.Background(theme.Surface).Border(1, theme.Border)
	}
	track.Children(func() {
		var target ui.Element
		for i, label := range labels {
			segment := parts.Segment(i).Padding(theme.Space(1), horizontalPadding).
				Radius(shellButtonRadius).TextColor(theme.Text).Label(label).Transition(shellColorMotion())
			if i == *selected {
				target = segment
				if !glassEnabled {
					segment.TextColor(theme.Accent)
				}
			} else if !segment.IsDisabled() {
				// On glass, a translucent lift marks hover and press without
				// covering the material with an opaque track.
				hover, pressed := theme.SurfaceHover, theme.SurfacePressed
				if glassEnabled {
					hover, pressed = theme.Text.Alpha(0.08), theme.Text.Alpha(0.12)
				}
				switch {
				case segment.Pressed():
					segment.Background(pressed)
				case segment.Hovered():
					segment.Background(hover)
				}
			}
			segment.Children(func() { ui.Text(c, label).SingleLine() })
		}
		if !target.Valid() {
			return
		}
		// Keep one decoration in the track so it can move behind every label.
		// Measuring the same text and padding also fits newly translated labels.
		selection := ui.Box(c.Key("selection")).AttachTo(target, ui.AnchorTopLeft, ui.AnchorTopLeft).
			Padding(theme.Space(1), horizontalPadding).Radius(shellButtonRadius).
			Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.12)).
			ZIndex(-1).IgnoreInput(true).AccessHidden(true).
			Transition(ui.ElementTransition{Position: true, Size: true, Duration: 180 * time.Millisecond, Ease: ui.EaseOut})
		if glassEnabled {
			selection.Background(ui.Transparent).Material(v.readerMaterial())
		} else {
			face := theme.Background
			if theme.Dark {
				face = theme.SurfaceHover
			}
			selection.Background(face).Border(1, theme.Border.Mix(theme.Text, 0.15))
		}
		selection.Children(func() { ui.Text(c, labels[*selected]).SingleLine().Opacity(0) })
	})
	return track
}
