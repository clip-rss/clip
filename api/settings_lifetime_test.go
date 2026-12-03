package api

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type waitingSettingsPicker struct {
	started chan struct{}
	release chan struct{}
	path    string
}

func (p *waitingSettingsPicker) pick() (string, error) {
	close(p.started)
	<-p.release
	return p.path, nil
}
func (p *waitingSettingsPicker) BackupDestination(string) (string, error) { return p.pick() }
func (p *waitingSettingsPicker) RestoreSource(string) (string, error)     { return p.pick() }
func (*waitingSettingsPicker) Emit(string, any)                           {}

func TestSettingsShutdownWaitsForPickerAndPreventsLateCopy(t *testing.T) {
	for _, restore := range []bool{false, true} {
		name := "backup"
		if restore {
			name = "restore"
		}
		t.Run(name, func(t *testing.T) {
			st := newTestStore(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			p := &waitingSettingsPicker{started: make(chan struct{}), release: make(chan struct{}), path: filepath.Join(t.TempDir(), "late.db")}
			s := NewSettingsServiceWithPlatform(st, nil, p)
			s.ctx = ctx
			result := make(chan error, 1)
			go func() {
				if restore {
					_, err := s.RestoreDatabase()
					result <- err
				} else {
					_, err := s.BackupDatabase()
					result <- err
				}
			}()
			select {
			case <-p.started:
			case <-time.After(5 * time.Second):
				t.Fatal("picker not started")
			}
			cancel()
			stopped := make(chan struct{})
			go func() { StopSettingsRequests(s); close(stopped) }()
			select {
			case <-stopped:
				t.Fatal("shutdown did not wait for picker")
			default:
			}
			close(p.release)
			select {
			case <-stopped:
			case <-time.After(5 * time.Second):
				t.Fatal("picker cleanup not joined")
			}
			if err := <-result; !errors.Is(err, context.Canceled) {
				t.Fatalf("late picker result: %v", err)
			}
			if _, err := os.Stat(p.path); !os.IsNotExist(err) {
				t.Fatal("late backup copy created")
			}
			if _, err := os.Stat(st.Path() + ".pending"); !os.IsNotExist(err) {
				t.Fatal("late restore staged")
			}
			if _, err := s.BackupDatabase(); !errors.Is(err, context.Canceled) {
				t.Fatal("closed settings accepted backup")
			}
		})
	}
}
