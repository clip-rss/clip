//go:build !windows

package main

// mygo requests macOS notification permission on first ShowContext and uses
// the system notification-click callback on running and cold launches.
func (*nativePlatform) initializeNotifications(string, bool) error { return nil }
