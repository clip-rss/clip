package main

import (
	"context"
	"fmt"
	"log"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

type dockBadgePermission struct {
	enabled    bool
	canRequest bool
}

type dockBadgeCenter interface {
	settings(func(dockBadgePermission))
	request(bool, func(bool, error))
	setCount(int, func(error))
}

type platformBadge struct {
	center      dockBadgeCenter
	latest      clipruntime.BadgeUpdate
	busy        bool
	requested   bool
	initialized bool
}

func (platform *nativePlatform) SetUnread(ctx context.Context, update clipruntime.BadgeUpdate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	mygo.App.WhenReady(func() {
		if platform.badge.center == nil {
			platform.badge.center = newNotificationDockBadgeCenter()
		}
		if platform.badge.center == nil {
			mygo.App.SetBadgeCount(update.Count)
			return
		}
		platform.badge.sync(update)
	})
	return nil
}

func (badge *platformBadge) sync(update clipruntime.BadgeUpdate) {
	badge.latest = update
	if badge.busy {
		return
	}
	badge.busy = true
	badge.center.settings(badge.applySettings)
}

func (badge *platformBadge) applySettings(permission dockBadgePermission) {
	switch {
	case permission.enabled:
		badge.publish()
	case permission.canRequest && badge.latest.Count > 0 && !badge.requested:
		badge.requested = true
		badge.center.request(badge.latest.NotificationsEnabled, func(granted bool, err error) {
			if err != nil {
				log.Printf("badge: request macOS authorization: %v", err)
			}
			if granted {
				badge.center.settings(badge.applySettings)
				return
			}
			badge.busy = false
		})
	default:
		badge.busy = false
	}
}

func (badge *platformBadge) publish() {
	if badge.initialized || badge.latest.Count == 0 {
		badge.publishLatestCount()
		return
	}
	badge.center.setCount(0, func(err error) {
		if err != nil {
			log.Printf("badge: clear macOS count at startup: %v", err)
		} else {
			badge.initialized = true
			if badge.latest.Count == 0 {
				badge.busy = false
				return
			}
		}
		badge.publishLatestCount()
	})
}

func (badge *platformBadge) publishLatestCount() {
	count := badge.latest.Count
	badge.center.setCount(count, func(err error) {
		if err != nil {
			log.Printf("badge: set macOS count: %v", err)
		} else if count == 0 {
			badge.initialized = true
		}
		badge.busy = false
		if badge.latest.Count != count {
			badge.sync(badge.latest)
		}
	})
}

const (
	badgeAuthorizationOption = 1 << iota
	soundAuthorizationOption
	alertAuthorizationOption
)

const (
	macBadgeSettingEnabled        = 2
	macAuthorizationNotDetermined = 0
	macSetBadgeSelector           = "setBadgeCount:withCompletionHandler:"
)

type notificationDockBadgeCenter objc.ID

func newNotificationDockBadgeCenter() dockBadgeCenter {
	if !mygo.App.IsPackaged() {
		return nil
	}
	bundle := objc.ID(objc.GetClass("NSBundle")).Send(objc.RegisterName("mainBundle"))
	if bundle.Send(objc.RegisterName("bundleIdentifier")) == 0 {
		return nil
	}
	class := objc.ID(objc.GetClass("UNUserNotificationCenter"))
	if byte(class.Send(objc.RegisterName("instancesRespondToSelector:"), objc.RegisterName(macSetBadgeSelector))) == 0 {
		return nil
	}
	center := class.Send(objc.RegisterName("currentNotificationCenter"))
	if center == 0 {
		return nil
	}
	return notificationDockBadgeCenter(center)
}

func (center notificationDockBadgeCenter) settings(done func(dockBadgePermission)) {
	response := objc.NewBlock(func(_ objc.Block, settings objc.ID) {
		permission := dockBadgePermission{
			enabled:    settings.Send(objc.RegisterName("badgeSetting")) == macBadgeSettingEnabled,
			canRequest: settings != 0 && settings.Send(objc.RegisterName("authorizationStatus")) == macAuthorizationNotDetermined,
		}
		mygo.App.WhenReady(func() { done(permission) })
	})
	defer response.Release()
	objc.ID(center).Send(objc.RegisterName("getNotificationSettingsWithCompletionHandler:"), response)
}

func (center notificationDockBadgeCenter) request(notificationsEnabled bool, done func(bool, error)) {
	options := uintptr(badgeAuthorizationOption)
	if notificationsEnabled {
		options |= soundAuthorizationOption | alertAuthorizationOption
	}
	response := objc.NewBlock(func(_ objc.Block, granted bool, value objc.ID) {
		err := badgeNotificationError(value)
		mygo.App.WhenReady(func() { done(granted, err) })
	})
	defer response.Release()
	objc.ID(center).Send(objc.RegisterName("requestAuthorizationWithOptions:completionHandler:"), options, response)
}

func (center notificationDockBadgeCenter) setCount(count int, done func(error)) {
	response := objc.NewBlock(func(_ objc.Block, value objc.ID) {
		err := badgeNotificationError(value)
		mygo.App.WhenReady(func() { done(err) })
	})
	defer response.Release()
	objc.ID(center).Send(objc.RegisterName(macSetBadgeSelector), count, response)
}

func badgeNotificationError(value objc.ID) error {
	if value == 0 {
		return nil
	}
	return fmt.Errorf("UserNotifications error %d", int(value.Send(objc.RegisterName("code"))))
}
