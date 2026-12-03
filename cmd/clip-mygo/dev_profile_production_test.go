//go:build production

package main

import "testing"

func TestProductionOpensSharedDataDirectoryWithoutFlag(t *testing.T) {
	if !productionDataDirectoryAllowed {
		t.Fatal("production build still refuses the shared Clip data directory")
	}
}

func TestProductionIgnoresDevProfileEnvironment(t *testing.T) {
	t.Setenv("MYGO_ENV", "development")
	t.Setenv("CLIP_MYGO_DEV_DATA_DIR", ".plan/dev")
	if got := nativeDevDataDirectory(""); got != "" {
		t.Fatalf("production accepted dev profile: %q", got)
	}
	if got := nativeDevDataDirectory(".plan/flag"); got != ".plan/flag" {
		t.Fatalf("production lost explicit profile: %q", got)
	}
}
