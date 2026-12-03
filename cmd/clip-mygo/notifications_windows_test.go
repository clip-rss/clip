//go:build windows

package main

import (
	"strings"
	"testing"
)

func TestNotificationLaunchCommandReplaysOnlyIsolatedDirectory(t *testing.T) {
	shared, err := notificationLaunchCommand(`C:\Apps\Clip.exe`, `C:\Users\me\AppData\Roaming\clip`, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(shared, "-data-dir") || !strings.Contains(shared, "-notification-url") {
		t.Fatalf("production launch must not replay -data-dir: %s", shared)
	}
	isolated, err := notificationLaunchCommand(`C:\Apps\Clip.exe`, `D:\review\copy`, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(isolated, `-data-dir "D:\review\copy"`) {
		t.Fatalf("isolated launch lost its directory: %s", isolated)
	}
	for name, tc := range map[string]struct {
		exe, profile string
		isolated     bool
	}{
		"quote in executable": {`C:\a"b\Clip.exe`, `D:\review`, true},
		"nul in directory":    {`C:\Apps\Clip.exe`, "D:\\re\x00view", true},
		"empty isolated":      {`C:\Apps\Clip.exe`, "", true},
	} {
		if _, err := notificationLaunchCommand(tc.exe, tc.profile, tc.isolated); err == nil {
			t.Errorf("%s: accepted unsafe command %q/%q", name, tc.exe, tc.profile)
		}
	}
}
