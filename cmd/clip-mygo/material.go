package main

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// glassSeamOverlap is how far a toolbar's glass extends past its visible
// rectangle. The plugin's rim and refraction follow the glass's own edges;
// where two panes' toolbars meet, those edges would draw a dark line along
// the seam, and near the toolbar's top and bottom the edge treatment turns
// into short hairlines. A clipping wrapper keeps the overhang out of sight,
// so the visible glass stops clear of every edge except where the toolbar
// border is drawn.
const glassSeamOverlap float32 = 10

// glassVerticalOverscan is how far the glass extends above and below the
// toolbar before the wrapper clips it. It has to clear the shader's bezel
// (~36 DIP) so the toolbar's own top and bottom edges never reach the
// visible band: otherwise their rim curls into the seam as short hairlines.
const glassVerticalOverscan float32 = 20

// toolbarGlass paints the glass behind a toolbar, overhanging its rectangle
// on the sides and clipped back to it above and below. The pane clip hides
// the side overhang; this wrapper hides the vertical edge treatment, so no
// rim runs along the toolbar's ends where they meet a neighbouring pane.
func toolbarGlass(c *ui.Context, material ui.Material) {
	ui.Box(c).Absolute().Left(-glassSeamOverlap).Right(-glassSeamOverlap).Top(0).Bottom(0).ZIndex(-1).PassThrough().Clip().Children(func() {
		ui.Box(c).Absolute().Left(0).Right(0).
			Top(-glassVerticalOverscan).Bottom(-glassVerticalOverscan).PassThrough().Material(material)
	})
}

func (v *runtimeView) progressiveToolbarBlurEnabled(c *ui.Context) bool {
	preferences := c.Preferences()
	return v.settings.LiquidGlass && !preferences.ReduceTransparency && !preferences.HighContrast
}

func progressiveToolbarBackdrop(c *ui.Context, height float32) {
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(height).PassThrough().
		Material(glass.Blur{Radius: 14, Mask: &ui.LinearGradient{From: ui.RGB(0, 0, 0), To: ui.Transparent, Angle: 180, End: 0.9}}).
		Children(func() {
			ui.Box(c.Key("toolbar-blur-tint")).Absolute().Top(0).Bottom(0).Left(0).Right(0).PassThrough().
				LinearGradient(ui.LinearGradient{From: c.Theme().Surface.Alpha(0.8), To: ui.Transparent, Angle: 180, Start: 0.65, End: 1})
		})
}

// readerGlass is shared by controls and floating toolbars.
// The renderer samples and refracts the painted backdrop; an opaque
// background on the same element would hide that effect.
// Keep the shader path on all platforms so the agreed visible refraction is
// consistent. The plugin honors the system Reduce Transparency preference.
func readerGlass() glass.Glass {
	// Clear reduces frosting and tonal coverage even on compact controls.
	return glass.Glass{Style: glass.Regular, Clarity: 0.5, Interactive: true}
}

func (v *runtimeView) readerMaterial() ui.Material {
	return v.glassMaterial(readerGlass())
}

func (v *runtimeView) tintedButtonMaterial(color ui.Color) ui.Material {
	material := readerGlass()
	material.Tint = color.Alpha(0.85)
	return v.glassMaterial(material)
}

func (v *runtimeView) glassMaterial(material glass.Glass) ui.Material {
	if v.settings.LiquidGlass {
		return material
	}
	return readerSolidSurface{tint: material.Tint}
}

// Choose the material per view so windows and profiles never share a mutable
// glass preference. Ordinary surfaces keep the same theme and control tint.
type readerSolidSurface struct {
	tint ui.Color
}

func (surface readerSolidSurface) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	color := p.Theme().Surface
	if surface.tint.A > 0 {
		color = surface.tint.Over(color)
	}
	p.FillRadii(box, radii, color)
	if p.Preferences().HighContrast {
		p.Stroke(box, p.Theme().Border, max(radii[0], radii[1], radii[2], radii[3]), 1)
	}
}
