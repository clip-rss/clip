//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"git.sr.ht/~jackmordaunt/go-toast/v2"
	"github.com/clip-rss/clip/internal/nativeactivation"
	"github.com/egoist/mygo"
	"golang.org/x/sys/windows/registry"
)

// go-toast initializes COM (MTA) once, on the thread that performs the first
// push, and never uninitializes it. Letting that thread return to Go's shared
// OS-thread pool would leave it permanently MTA; a later taskbar badge call
// pinned to the same thread then fails with RPC_E_CHANGED_MODE ("无法在设置
// 线程模式后对其加以更改"). Serializing pushes onto one pinned worker keeps the
// MTA state out of the pool for the whole process lifetime, and also matches
// go-toast's assumption that every push runs on its initialized thread.
type notificationJob struct {
	notification toast.Notification
	result       chan error
}

var (
	notificationWorkerOnce sync.Once
	notificationJobs       = make(chan notificationJob)
)

func pushNotification(n toast.Notification) error {
	notificationWorkerOnce.Do(func() {
		go func() {
			runtime.LockOSThread() // never unlocked: the thread stays MTA
			for job := range notificationJobs {
				job.result <- job.notification.Push()
			}
		}()
	})
	result := make(chan error, 1)
	notificationJobs <- notificationJob{notification: n, result: result}
	return <-result
}

// notificationLaunchCommand builds the URL-protocol command Windows runs when
// the user activates a notification. Production packages run from the shared
// data directory already, and passing it as -data-dir would be rejected by the
// isolation guard on the cold start, so only isolated profiles replay it.
func notificationLaunchCommand(exe, profile string, isolated bool) (string, error) {
	if strings.ContainsAny(exe+profile, "\"\x00") {
		return "", fmt.Errorf("invalid notification command path")
	}
	if isolated {
		if profile == "" {
			return "", fmt.Errorf("isolated notification command requires a data directory")
		}
		return `"` + exe + `" -data-dir "` + profile + `" -notification-url "%1"`, nil
	}
	return `"` + exe + `" -notification-url "%1"`, nil
}

func (p *nativePlatform) initializeNotifications(profile string, isolated bool) error {
	identity := nativeactivation.ForProfile(profile)
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+identity.Scheme, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.SetStringValue("", "URL:Clip native notification"); err != nil {
		return err
	}
	if err := key.SetStringValue("URL Protocol", ""); err != nil {
		return err
	}
	command, _, err := registry.CreateKey(key, `shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer command.Close()
	launch, err := notificationLaunchCommand(exe, profile, isolated)
	if err != nil {
		return err
	}
	if err := command.SetStringValue("", launch); err != nil {
		return err
	}
	// Each migration profile has its own activator, leaving the legacy Clip
	// registration and other isolated profiles independent.
	if err := toast.SetAppData(toast.AppData{AppID: identity.AppID, GUID: identity.GUID}); err != nil {
		return err
	}
	appKey, err := registry.OpenKey(registry.CURRENT_USER, `Software\Classes\AppUserModelId\`+identity.AppID, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer appKey.Close()
	if err := appKey.SetStringValue("DisplayName", "Clip"); err != nil {
		return err
	}
	p.send = func(ctx context.Context, o mygo.NotificationOptions) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		id, ok := notificationArticleID(o.ID)
		if !ok {
			return fmt.Errorf("invalid notification ID: %s", strconv.Quote(o.ID))
		}
		n := toast.Notification{AppID: identity.AppID, Title: o.Title, Body: o.Body, ActivationType: toast.Protocol, ActivationArguments: identity.URL(id)}
		return pushNotification(n)
	}
	return nil
}
