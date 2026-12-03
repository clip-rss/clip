package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/scheduler"
	"github.com/clip-rss/clip/internal/secret"
	"github.com/clip-rss/clip/internal/store"
)

// ServiceGraph contains business APIs shared by both application entries.
// It neither starts the scheduler nor owns the caller's database.
type ServiceGraph struct {
	Feeds      *FeedService
	Items      *ItemService
	Categories *CategoryService
	Settings   *SettingsService
	WebDAV     *WebDAVConfigService
	OPML       *OPMLService
	OPMLBackup *OPMLBackupService
	Fonts      *FontService
	System     *SystemService
}

type ServicePlatforms struct {
	Settings SettingsPlatform
	System   SystemPlatform
	Updates  UpdatePlatform
	SaveOPML func(string) (string, error)
	Fonts    FontPlatform
	Emit     func(string, any)
}

// LegacyServicePlatforms keeps the retained entry's platform defaults confined
// to one place; native builds supply their own implementations instead.
func LegacyServicePlatforms() ServicePlatforms {
	return ServicePlatforms{Settings: defaultSettingsPlatform(), System: defaultSystemPlatform(), SaveOPML: defaultOPMLSaveDialog,
		Fonts: defaultFontPlatform()}
}

type ServiceGraphOptions struct {
	Context        context.Context
	Platforms      ServicePlatforms
	DownloadClient *http.Client
	ProxyAppliers  []ProxyApplier
	FontDirectory  string
	LogDirectory   string
	Version        string
	ChangelogURL   string
}

func AssembleServices(st *store.Store, ft *fetcher.Fetcher, sch *scheduler.Scheduler, cipher *secret.Cipher, options ServiceGraphOptions) *ServiceGraph {
	p := options.Platforms
	if p.System == nil {
		p.System = unavailableSystemPlatform{}
	}
	p.Fonts.Context = options.Context
	p.Fonts.Directory = options.FontDirectory
	g := &ServiceGraph{
		Feeds: NewFeedService(st, ft, sch), Items: NewItemService(st, ft), Categories: NewCategoryService(st),
		Settings: NewSettingsServiceWithPlatform(st, sch, p.Settings, options.ProxyAppliers...),
		WebDAV:   NewWebDAVConfigService(st, cipher),
		OPML:     NewOPMLServiceWithSaveDialog(st, ft.Client(), p.Emit, p.SaveOPML),
		Fonts:    NewFontServiceWithPlatform(ft.Client(), options.DownloadClient, p.Fonts),
		System: &SystemService{AppVersion: options.Version, ChangelogURL: options.ChangelogURL, Store: st,
			OnlineChangedFn: func(online bool) { sch.SetOfflineMode(!online) },
			LanguageFn: func() string {
				if settings, err := st.GetSettings(); err == nil {
					return settings.Language
				}
				return "en"
			}, HTTPClient: ft.Client()},
	}
	ConfigureSystemPlatform(g.System, p.System)
	ConfigureSystemUpdates(g.System, p.Updates)
	g.System.logDirectory = options.LogDirectory
	g.Items.ctx = options.Context
	g.Feeds.ctx = options.Context
	g.System.ctx = options.Context
	g.WebDAV.ctx = options.Context
	g.OPML.ctx = options.Context
	g.Settings.ctx = options.Context
	g.OPMLBackup = NewOPMLBackupService(st, g.WebDAV, g.OPML)
	g.OPMLBackup.ctx = options.Context
	return g
}

type unavailableSystemPlatform struct{}

func (unavailableSystemPlatform) OpenDirectory(string) error {
	return errors.New("directory platform adapter unavailable")
}
func (unavailableSystemPlatform) SaveImage(string, string) (string, error) {
	return "", errors.New("image save platform adapter unavailable")
}

// StopServices cancels and joins manual backups before the caller closes SQLite.
func StopServices(g *ServiceGraph) {
	if g != nil {
		StopSettingsRequests(g.Settings)
		StopOPMLRequests(g.OPML)
		StopSystemRequests(g.System)
		StopWebDAVRequests(g.WebDAV)
		StopFeedRequests(g.Feeds)
		StopItemRequests(g.Items)
		StopFontRequests(g.Fonts)
		StopOPMLBackup(g.OPMLBackup)
	}
}
