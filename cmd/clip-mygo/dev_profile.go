//go:build !production

package main

import (
	"os"

	"github.com/egoist/mygo"
)

// Development builds must never fall back to the daily database.
const productionDataDirectoryAllowed = false

// The pinned mygo dev CLI launches the app without command-line arguments.
// Require an explicit profile through its environment instead; normal launches
// continue to require -data-dir and never fall back to the daily database.
func nativeDevDataDirectory(argument string) string {
	// MyGo consumes MYGO_DEV during package initialization; MYGO_ENV is
	// retained. IsDev also rejects releases built by the framework CLI.
	if argument != "" || os.Getenv("MYGO_ENV") != "development" || !mygo.IsDev() {
		return argument
	}
	return os.Getenv("CLIP_MYGO_DEV_DATA_DIR")
}
