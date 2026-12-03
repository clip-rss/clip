package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Retained ArticleListSkeleton: eight 88-DIP rows, clipped to the list pane.
func (v *runtimeView) articleSkeleton(c *ui.Context) {
	container := ui.Column(c.Key("article-skeleton")).Fill().MinHeight(0).MinWidth(0).Padding(8, 12).Clip().Role(ui.RoleStatus).Label(v.text("native.loading")).Busy(true)
	phase := float32(0)
	if !v.reduceMotion(c) {
		phase = container.Timeline("shimmer", ui.TimelineOptions{Repeat: ui.RepeatForever}).Tween(ui.Tween{
			From: -200, To: 200, Duration: 1500 * time.Millisecond, Ease: ui.CubicBezier(0.42, 0, 0.58, 1),
		})
	}
	container.Children(func() {
		for i := 0; i < 8; i++ {
			ui.Row(c.Key(i)).FillWidth().Height(88).Shrink(0).Padding(8, 0).Gap(8).AlignItems(ui.Start).
				BorderWidth(0, 0, 1, 0).BorderColor(c.Theme().Border).Children(func() {
				dot := ui.Box(c).Width(8).Height(8).Shrink(0).Margin(5, 0, 0).Radius(4)
				v.skeletonMaterial(c, dot, phase)
				ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
					v.skeletonMaterial(c, ui.Box(c).WidthPercent(80).Height(18).Radius(8), phase)
					v.skeletonMaterial(c, ui.Box(c).WidthPercent(95).Height(14).Margin(4, 0, 0).Radius(8), phase)
					v.skeletonMaterial(c, ui.Box(c).WidthPercent(40).Height(12).Radius(8), phase)
				})
			})
		}
	})
}

func (v *runtimeView) skeletonMaterial(c *ui.Context, bar ui.Element, phase float32) {
	bar.Background(c.Theme().Surface).Clip()
	if v.reduceMotion(c) {
		return
	}
	bar.Children(func() {
		// CSS background-repeat keeps a gradient visible throughout the sweep.
		for _, offset := range []float32{-200, 0, 200} {
			ui.Box(c).Absolute().LeftPercent(phase + offset).Top(0).Bottom(0).WidthPercent(200).LinearGradient(ui.LinearGradient{
				Angle: 90, Stops: []ui.GradientStop{{Color: c.Theme().Surface, At: 0}, {Color: c.Theme().SurfaceHover, At: 0.5}, {Color: c.Theme().Surface, At: 1}},
			})
		}
	})
}
