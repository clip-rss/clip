package main

import (
	"slices"
	"testing"

	clipruntime "github.com/clip-rss/clip/internal/runtime"
)

type recordedDockBadgeCenter struct {
	replySettings      func(dockBadgePermission)
	replyRequest       func(bool, error)
	replyCount         func(error)
	settingsReads      int
	requestsWithAlerts []bool
	counts             []int
}

func (center *recordedDockBadgeCenter) settings(done func(dockBadgePermission)) {
	center.settingsReads++
	center.replySettings = done
}

func (center *recordedDockBadgeCenter) request(notificationsEnabled bool, done func(bool, error)) {
	center.requestsWithAlerts = append(center.requestsWithAlerts, notificationsEnabled)
	center.replyRequest = done
}

func (center *recordedDockBadgeCenter) setCount(count int, done func(error)) {
	center.counts = append(center.counts, count)
	center.replyCount = done
}

func TestDockBadgeRepublishesCountOnceOnStartup(test *testing.T) {
	center := &recordedDockBadgeCenter{}
	badge := platformBadge{center: center}
	badge.sync(clipruntime.BadgeUpdate{Count: 42})
	center.replySettings(dockBadgePermission{enabled: true})
	if !slices.Equal(center.counts, []int{0}) {
		test.Fatalf("startup must clear the prior system count first: %v", center.counts)
	}
	center.replyCount(nil)
	if !slices.Equal(center.counts, []int{0, 42}) {
		test.Fatalf("startup did not republish the unread count after clearing: %v", center.counts)
	}
	center.replyCount(nil)
	badge.sync(clipruntime.BadgeUpdate{Count: 41})
	center.replySettings(dockBadgePermission{enabled: true})
	if !slices.Equal(center.counts, []int{0, 42, 41}) {
		test.Fatalf("subsequent updates should not clear first: %v", center.counts)
	}
}

func TestDockBadgeDoesNotRestoreCountDisabledDuringStartupClear(test *testing.T) {
	center := &recordedDockBadgeCenter{}
	badge := platformBadge{center: center}
	badge.sync(clipruntime.BadgeUpdate{Count: 20})
	center.replySettings(dockBadgePermission{enabled: true})
	badge.sync(clipruntime.BadgeUpdate{})
	center.replyCount(nil)
	if !slices.Equal(center.counts, []int{0}) || badge.busy {
		test.Fatalf("disabling the badge should leave it cleared: counts=%v busy=%t", center.counts, badge.busy)
	}
}

func TestDockBadgeRequestsPermissionOnlyForPositiveCounts(test *testing.T) {
	for _, scenario := range []struct {
		name                 string
		notificationsEnabled bool
	}{
		{name: "badge alone"},
		{name: "badge and notifications", notificationsEnabled: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			center := &recordedDockBadgeCenter{}
			badge := platformBadge{center: center}
			badge.sync(clipruntime.BadgeUpdate{NotificationsEnabled: scenario.notificationsEnabled})
			center.replySettings(dockBadgePermission{canRequest: true})
			if len(center.requestsWithAlerts) != 0 || len(center.counts) != 0 {
				test.Fatal("empty badge requested authorization or wrote a count")
			}

			badge.sync(clipruntime.BadgeUpdate{Count: 20, NotificationsEnabled: scenario.notificationsEnabled})
			center.replySettings(dockBadgePermission{canRequest: true})
			if !slices.Equal(center.requestsWithAlerts, []bool{scenario.notificationsEnabled}) || len(center.counts) != 0 {
				test.Fatalf("before permission: requests=%v counts=%v", center.requestsWithAlerts, center.counts)
			}
			center.replyRequest(true, nil)
			if center.settingsReads != 3 || len(center.counts) != 0 {
				test.Fatal("expected updated system settings after permission grant")
			}
			center.replySettings(dockBadgePermission{enabled: true})
			center.replyCount(nil)
			if !slices.Equal(center.counts, []int{0, 20}) {
				test.Fatalf("granted write: %v", center.counts)
			}
		})
	}
}

func TestDockBadgeDoesNotRepeatPermissionRequest(test *testing.T) {
	center := &recordedDockBadgeCenter{}
	badge := platformBadge{center: center}
	badge.sync(clipruntime.BadgeUpdate{Count: 20})
	center.replySettings(dockBadgePermission{canRequest: true})
	center.replyRequest(false, nil)
	badge.sync(clipruntime.BadgeUpdate{Count: 21})
	center.replySettings(dockBadgePermission{canRequest: true})
	badge.sync(clipruntime.BadgeUpdate{Count: 22})
	center.replySettings(dockBadgePermission{})
	if len(center.requestsWithAlerts) != 1 || len(center.counts) != 0 {
		test.Fatalf("after permission denial: requests=%v counts=%v", center.requestsWithAlerts, center.counts)
	}
	badge.sync(clipruntime.BadgeUpdate{Count: 23})
	center.replySettings(dockBadgePermission{enabled: true})
	center.replyCount(nil)
	if !slices.Equal(center.counts, []int{0, 23}) {
		test.Fatalf("after enabling system badges: %v", center.counts)
	}
}

func TestDockBadgeUsesLatestCountAfterPermissionPrompt(test *testing.T) {
	center := &recordedDockBadgeCenter{}
	badge := platformBadge{center: center}
	badge.sync(clipruntime.BadgeUpdate{Count: 20})
	center.replySettings(dockBadgePermission{canRequest: true})
	badge.sync(clipruntime.BadgeUpdate{})
	center.replyRequest(true, nil)
	center.replySettings(dockBadgePermission{enabled: true})
	if !slices.Equal(center.counts, []int{0}) {
		test.Fatalf("badge revived a count cleared during authorization: %v", center.counts)
	}
}

func TestDockBadgeCoalescesUpdatesDuringNativeWrite(test *testing.T) {
	center := &recordedDockBadgeCenter{}
	badge := platformBadge{center: center}
	badge.sync(clipruntime.BadgeUpdate{Count: 20})
	center.replySettings(dockBadgePermission{enabled: true})
	center.replyCount(nil)
	badge.sync(clipruntime.BadgeUpdate{Count: 21})
	badge.sync(clipruntime.BadgeUpdate{})
	if center.settingsReads != 1 || !slices.Equal(center.counts, []int{0, 20}) {
		test.Fatalf("overlapping writes: reads=%d counts=%v", center.settingsReads, center.counts)
	}
	center.replyCount(nil)
	center.replySettings(dockBadgePermission{enabled: true})
	if !slices.Equal(center.counts, []int{0, 20, 0}) {
		test.Fatalf("did not apply latest count after writing: %v", center.counts)
	}
}
