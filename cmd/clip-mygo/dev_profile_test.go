//go:build !production

package main

import "testing"

func TestDevelopmentBuildsNeverUseSharedDataDirectory(t *testing.T) {
	if productionDataDirectoryAllowed {
		t.Fatal("development build may open the shared Clip data directory")
	}
}

func TestNativeDevDataDirectoryRequiresExplicitProfile(t *testing.T) {
	for _, test := range []struct {
		name, argument, dev, profile, want string
	}{
		{name: "normal launch still requires flag", profile: ".plan/dev", want: ""},
		{name: "dev without profile still requires flag", dev: "development", want: ""},
		{name: "CLI dev profile", dev: "development", profile: ".plan/dev", want: ".plan/dev"},
		{name: "flag takes precedence", argument: ".plan/flag", dev: "development", profile: ".plan/dev", want: ".plan/flag"},
		{name: "production environment rejects profile", dev: "production", profile: ".plan/dev", want: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("MYGO_ENV", test.dev)
			t.Setenv("CLIP_MYGO_DEV_DATA_DIR", test.profile)
			if got := nativeDevDataDirectory(test.argument); got != test.want {
				t.Fatalf("profile = %q, want %q", got, test.want)
			}
		})
	}
}
