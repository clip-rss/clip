package nativeactivation

import "testing"

func TestNotificationIdentityConfinesActivationToProfile(t *testing.T) {
	a, b := ForProfile(t.TempDir()), ForProfile(t.TempDir())
	if a.Key == b.Key || a.GUID == b.GUID || a.AppID == b.AppID {
		t.Fatal("isolated profiles share registration")
	}
	if id, err := a.Parse(a.URL(42)); err != nil || id != 42 {
		t.Fatalf("activation: %d/%v", id, err)
	}
	for _, raw := range []string{b.URL(42), a.URL(0), a.URL(-1), a.URL(42) + "?data-dir=other", a.URL(42) + "#other", a.Scheme + "://article/1/2", a.Scheme + "://user@article/42"} {
		if _, err := a.Parse(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}
