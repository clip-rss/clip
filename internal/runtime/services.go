package runtime

import (
	"context"
	"fmt"
	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/download"
	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/lifetime"
	"github.com/clip-rss/clip/internal/notify"
	"github.com/clip-rss/clip/internal/scheduler"
	"github.com/clip-rss/clip/internal/secret"
	"github.com/clip-rss/clip/internal/store"
	"path/filepath"
	"sync"
	"time"
)

type Services struct {
	operations      lifetime.Group
	mu              sync.Mutex
	closed          bool
	closing         bool
	closeDone       chan struct{}
	closeErr        error
	Store           *store.Store
	Fetcher         *fetcher.Fetcher
	Scheduler       *scheduler.Scheduler
	Host            Host
	Events          *EventBus
	Notifier        *notify.Service
	Cipher          *secret.Cipher
	CredentialError error
	Business        *api.ServiceGraph
	DownloadProxy   *download.Proxy
	badge           BadgeSink
	cancel          context.CancelFunc
	lock            *DatabaseLock
	lifecycle       *Lifecycle
	startedAt       time.Time
}

func OpenServices(paths Paths) (*Services, error) { return OpenServicesWithHost(paths, HostFuncs{}) }
func OpenServicesWithHost(paths Paths, host Host) (*Services, error) {
	return OpenServicesWithOptions(paths, ServiceOptions{Host: host})
}

type ServiceOptions struct {
	Host               Host
	NotificationSender notify.Sender
	Platforms          api.ServicePlatforms
	Version            string
	ChangelogURL       string
	DownloadProxy      *download.Proxy
	Badge              BadgeSink
}

func OpenServicesWithOptions(paths Paths, options ServiceOptions) (*Services, error) {
	host := options.Host
	if err := paths.Ensure(); err != nil {
		return nil, err
	}
	lock, err := AcquireDatabaseLock(paths.Database)
	if err != nil {
		return nil, err
	}
	st, err := store.OpenAt(paths.Database)
	if err != nil {
		_ = lock.Close()
		return nil, fmt.Errorf("open store: %w", err)
	}
	events := &EventBus{}
	var notifier *notify.Service
	if options.NotificationSender != nil {
		notifier = notify.NewService(st, options.NotificationSender)
	}
	var schedulerNotifier scheduler.Notifier
	if notifier != nil {
		schedulerNotifier = notifier
	}
	ft, sch, err := AssembleBusiness(st, events, schedulerNotifier)
	if err != nil {
		_ = st.Close()
		_ = lock.Close()
		return nil, err
	}
	s := &Services{Store: st, Fetcher: ft, Scheduler: sch, Host: host, Events: events, lock: lock}
	s.badge = options.Badge
	s.Notifier = notifier
	// Match the legacy entry: key failures disable credential operations while
	// leaving ordinary feed and reading services available.
	s.Cipher, s.CredentialError = secret.NewCipher(filepath.Join(filepath.Dir(st.Path()), secret.KeyFileName))
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.DownloadProxy = options.DownloadProxy
	if s.DownloadProxy == nil {
		s.DownloadProxy = &download.Proxy{}
	}
	settings, err := st.GetSettings()
	if err != nil {
		cancel()
		_ = st.Close()
		_ = lock.Close()
		return nil, err
	}
	s.DownloadProxy.SetProxy(settings.ProxyHost, settings.ProxyPort)
	platforms := options.Platforms
	if platforms.Emit == nil {
		platforms.Emit = events.Emit
	}
	if platforms.Fonts.Emit == nil {
		platforms.Fonts.Emit = events.Emit
	}
	s.Business = api.AssembleServices(st, ft, sch, s.Cipher, api.ServiceGraphOptions{
		Context: ctx, Platforms: platforms, FontDirectory: paths.Fonts, LogDirectory: paths.Logs,
		DownloadClient: download.NewClient(s.DownloadProxy), ProxyAppliers: []api.ProxyApplier{ft.Client(), s.DownloadProxy},
		Version: options.Version, ChangelogURL: options.ChangelogURL,
	})
	s.lifecycle = NewLifecycle(schedulerComponent{sch})
	return s, nil
}
func (s *Services) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.closing {
		return fmt.Errorf("runtime is closed")
	}
	if !s.startedAt.IsZero() {
		return nil
	}
	if err := s.lifecycle.Start(ctx); err != nil {
		return err
	}
	s.startedAt = time.Now()
	return nil
}
func (s *Services) Close(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return s.closeErr
	}
	if s.closing {
		done := s.closeDone
		s.mu.Unlock()
		<-done
		s.mu.Lock()
		err := s.closeErr
		s.mu.Unlock()
		return err
	}
	s.closing = true
	s.closeDone = make(chan struct{})
	s.mu.Unlock()
	// Do not hold the state mutex while waiting: request cleanup and event
	// callbacks may legitimately read Status during shutdown.
	err := s.lifecycle.Stop(ctx)
	s.cancel()
	s.operations.Stop()
	api.StopServices(s.Business)
	if e := s.Store.Close(); err == nil {
		err = e
	}
	if e := s.lock.Close(); err == nil {
		err = e
	}
	s.mu.Lock()
	s.closed = true
	s.closing = false
	s.startedAt = time.Time{}
	s.closeErr = err
	close(s.closeDone)
	s.mu.Unlock()
	return err
}

type schedulerComponent struct{ s *scheduler.Scheduler }

func (c schedulerComponent) Start(ctx context.Context) error { c.s.Start(ctx); return nil }
func (c schedulerComponent) Stop(context.Context) error      { c.s.Stop(); return nil }
