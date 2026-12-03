package runtime

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestConcurrentCloseAllowsCleanupToReadStatus(t *testing.T) {
	s, err := OpenServices(testPathsAt(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, done, err := s.operations.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	observed := make(chan bool, 1)
	release := make(chan struct{})
	go func() { <-ctx.Done(); observed <- s.Status().Running; <-release; done() }()
	closed := make(chan error, 2)
	go func() { closed <- s.Close(context.Background()) }()
	select {
	case running := <-observed:
		if running {
			t.Fatal("closing runtime still running")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown held mutex needed by request cleanup")
	}
	if err := s.Start(context.Background()); err == nil {
		t.Fatal("runtime started while closing")
	}
	go func() { closed <- s.Close(context.Background()) }()
	close(release)
	for range 2 {
		select {
		case err := <-closed:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent close did not finish")
		}
	}
}

func TestSharedServicesUseIsolatedPathsAndLiveProxy(t *testing.T) {
	root := t.TempDir()
	p := Paths{Root: root, Database: root + "/clip.db", Fonts: root + "/fonts", Logs: root + "/logs"}
	s, err := OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	if s.Business.Settings.DatabasePath() != p.Database {
		t.Fatal("API graph uses another database")
	}
	if _, err := s.Business.Fonts.ListInstalledFonts(); err != nil {
		t.Fatal(err)
	}
	settings, err := s.Business.Settings.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ProxyHost, settings.ProxyPort = "127.0.0.1", 54321
	if err := s.Business.Settings.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodGet, "https://example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := s.DownloadProxy.ProxyFunc()(req)
	if err != nil || proxy == nil || proxy.Host != "127.0.0.1:54321" {
		t.Fatalf("download proxy did not follow shared settings: %v %v", proxy, err)
	}
	if _, err := s.Business.Settings.BackupDatabase(); err == nil {
		t.Fatal("headless runtime unexpectedly acquired a legacy dialog")
	}
}

func TestOpenServicesLifecycle(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	p.Database = p.Root + "/clip.db"
	p.Fonts = p.Root + "/fonts"
	p.Logs = p.Root + "/logs"
	s, err := OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !s.Status().Running {
		t.Fatal("started runtime is not running")
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.Status().Running {
		t.Fatal("closed runtime is still running")
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(context.Background()); err == nil {
		t.Fatal("closed runtime restarted")
	}
	lock, err := AcquireDatabaseLock(p.Database)
	if err != nil {
		t.Fatal("closed runtime retained database lock:", err)
	}
	defer lock.Close()
}
