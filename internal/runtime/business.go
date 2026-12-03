package runtime

import (
	"fmt"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/scheduler"
	"github.com/clip-rss/clip/internal/store"
)

// AssembleBusiness is shared by the legacy and native entry points. It does
// not start background work or take ownership of the caller's database.
func AssembleBusiness(st *store.Store, emitter scheduler.Emitter, notifier scheduler.Notifier) (*fetcher.Fetcher, *scheduler.Scheduler, error) {
	settings, err := st.GetSettings()
	if err != nil {
		return nil, nil, fmt.Errorf("read settings: %w", err)
	}
	ft := fetcher.New()
	if settings.ProxyHost != "" && settings.ProxyPort > 0 {
		ft.Client().SetProxy(settings.ProxyHost, settings.ProxyPort)
	}
	sch := scheduler.New(st, ft,
		scheduler.WithEmitter(emitter), scheduler.WithNotifier(notifier),
		scheduler.WithConfig(scheduler.Config{DefaultInterval: time.Duration(settings.DefaultUpdateInterval) * time.Minute}))
	return ft, sch, nil
}
