package main

import (
	"context"
	"image/color"
	"runtime"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/services/dock"
)

// wailsBadgeSink keeps the existing Dock service and frontend bindings while
// exposing the same narrow unread policy as the native entry.
type wailsBadgeSink struct{ service *dock.DockService }

type wailsUpdatePlatform struct{ controller *updateController }

func (p wailsUpdatePlatform) Check()                  { p.controller.check() }
func (p wailsUpdatePlatform) CheckSilent()            { p.controller.checkSilent() }
func (p wailsUpdatePlatform) ConfirmedNoUpdate() bool { return p.controller.confirmedNoUpdate() }

func (s wailsBadgeSink) SetUnread(ctx context.Context, count int, enabled bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !enabled || count <= 0 {
		return s.service.RemoveBadge()
	}
	if runtime.GOOS == "windows" {
		red := color.RGBA{R: 255, A: 255}
		return s.service.SetCustomBadge("", dock.BadgeOptions{TextColour: red, BackgroundColour: red})
	}
	return s.service.SetBadge(strconv.Itoa(count))
}
