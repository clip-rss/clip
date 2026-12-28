package main

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/clip-rss/clip/api"
	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"github.com/clip-rss/clip/internal/readermedia"
	clipruntime "github.com/clip-rss/clip/internal/runtime"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	sidebarMinWidth float32 = 250
	listMinWidth    float32 = 350
)

type articleListQuery struct {
	feedID, categoryID int64
	term, filter       string
}

// runtimeView connects the native shell and reader to shared application services.
type runtimeView struct {
	services              *clipruntime.Services
	favicons              *faviconCache
	requests              *clipruntime.ReaderRequests
	state                 clipruntime.UIState
	settings              store.Settings
	startupFilter         string
	settingsPage          settingsPageState
	remoteOPML            remoteOPMLState
	updater               *nativeUpdateController
	fontDownloadID        string
	fontDownloaded        int64
	fontDownloadTotal     int64
	fontPreview           ui.ImageSource
	fontPreviewID         string
	fontPreviewImageID    string
	fontPreviewBusy       bool
	fontPreviewError      string
	fontToast             messageToastState
	fontPreviewToast      messageToastState
	fontFeedbackRevision  uint64
	fontPreviewRevision   uint64
	appearanceChanged     func()
	refreshing            bool
	refreshingFeeds       map[int64]bool
	reloadMu              sync.Mutex
	reloadTimer           *time.Timer
	reloadGeneration      uint64
	reloadSelectedID      int64
	stateVersion          uint64
	multiSelect           bool
	selectedFeeds         map[int64]bool
	forceRefresh          func()
	refreshCurrent        func()
	importSource          func(string) (string, error)
	importing             bool
	interactions          shellInteractions
	feedback              feedbackMessage
	displayedFeedback     string
	listLoading           bool
	listError             string
	loadedArticleQuery    *articleListQuery
	selectionLoading      bool
	fullLoading           bool
	fontLoading           bool
	fontFeedback          feedbackMessage
	fontError             string
	readerScroll          ui.ScrollState
	readerHeight          float32
	reader                readerDocument
	readerPositions       map[readerLocation]float32
	readerReflow          bool
	readerWidth           float32
	mediaRelay            *readermedia.Relay
	media                 *readerMedia
	lightboxOpen          bool
	lightboxKey           string
	lightboxScale         float32
	lightboxRotation      float32
	lightboxOffset        ui.Point
	saveReaderImage       func(string, string)
	fontDirectory         string
	readerFonts           []readerFont
	showSummary           bool
	ai                    aiSummaryState
	noteOpen              bool
	noteError             string
	typographyOpen        bool
	showSettingsWindow    func()
	showSettingsMessage   func(mygo.MessageOptions) (mygo.MessageResult, error)
	showFontWindow        func()
	showFontPreviewWindow func()
	showRemoteOPMLWindow  func()
	closeRemoteOPMLWindow func()
	sidebar, list         float32
	feeds                 []store.Feed
	categories            []store.Category
	categoryID            int64
	pendingArticle        int64
	treeEdit              treeEditor
	refreshOne            func(int64)
	refreshFeeds          func([]int64)
	unread                map[int64]int
	totalUnread           int
	fonts                 []api.FontDef
	items                 []store.Item
	articleListState      ui.ListState
	articleScroll         ui.ScrollState
	selected              *store.Item
	feedID                int64
	query, note, status   string
}

func newRuntimeView(services *clipruntime.Services) (*runtimeView, error) {
	state, err := services.LoadUIState()
	if err != nil {
		return nil, err
	}
	feeds, err := services.Business.Feeds.ListFeeds()
	if err != nil {
		return nil, err
	}
	settings, err := services.Business.Settings.GetSettings()
	if err != nil {
		return nil, err
	}
	if normalized := normalizeAppearanceSettings(settings); normalized != settings {
		if err := services.Business.Settings.UpdateSettings(normalized); err != nil {
			return nil, err
		}
		settings = normalized
	}
	startupFilter := defaultStartupFilter
	if _, err := services.Store.GetJSONSetting(startupFilterKey, &startupFilter); err != nil {
		return nil, err
	}
	if !slices.Contains(articleFilters[:], startupFilter) {
		startupFilter = defaultStartupFilter
	}
	v := &runtimeView{services: services, state: state, settings: settings, startupFilter: startupFilter,
		interactions: shellInteractions{filter: startupFilter},
		sidebar:      max(sidebarMinWidth, float32(state.SidebarWidth)), list: max(listMinWidth, float32(state.ListWidth)), feeds: feeds}
	v.categories, err = services.Business.Categories.ListCategories()
	if err != nil {
		return nil, err
	}
	v.reloadCounts()
	v.refreshSummaryConfig()
	return v, nil
}

func (v *runtimeView) text(key string) string {
	return i18n.Text(v.settings.Language, key, nil)
}

// shellSelection keeps the selection state available to assistive technology
// while using Clip's subtle selection colors for navigation and article rows.
func shellSelection(button ui.Element, theme *ui.Theme, selected bool, opacity float32) ui.Element {
	button = button.Selected(selected)
	if selected {
		button = button.Background(theme.Background.Mix(theme.Accent, opacity)).TextColor(theme.Accent)
	}
	return button
}

func (v *runtimeView) search() {
	if v.requests != nil {
		v.requests.CancelSearch()
	}
	v.loadItems(true)
}

func (v *runtimeView) loadItems(remember bool) {
	query := articleListQuery{feedID: v.feedID, categoryID: v.categoryID, term: strings.TrimSpace(v.query), filter: v.interactions.filter}
	if remember && query.term != "" {
		if err := v.services.RememberSearch(query.term); err != nil {
			v.status = err.Error()
			return
		}
		state, err := v.services.LoadUIState()
		if err != nil {
			v.status = err.Error()
			return
		}
		v.state.SearchHistory = state.SearchHistory
	}
	if v.requests == nil {
		// Renderer-only builds (tests and the initial frame before services
		// are attached) have nothing to query yet.
		return
	}
	keepList := !remember && v.loadedArticleQuery != nil && *v.loadedArticleQuery == query
	v.listLoading, v.listError = !keepList, ""
	allowed := v.scopeFeeds()
	v.requests.SearchFiltered(query.feedID, query.term, query.filter, func(items []store.Item, err error) {
		v.listLoading = false
		if err != nil {
			if !keepList {
				v.listError = err.Error()
			}
			v.status = err.Error()
			return
		}
		v.loadedArticleQuery = &query
		v.items = items
		if allowed != nil {
			v.items = nil
			for _, item := range items {
				if allowed[item.FeedID] {
					v.items = append(v.items, item)
				}
			}
		}
		message := feedbackMessage{key: "article.searchResult", parameters: map[string]string{"count": strconv.Itoa(len(v.items))}}
		if remember {
			v.status = ""
		}
		v.feedback = message
	})
}

func (v *runtimeView) saveLayout() {
	state := v.state
	state.SidebarWidth, state.ListWidth = int(v.sidebar), int(v.list)
	if state.SidebarWidth == v.state.SidebarWidth && state.ListWidth == v.state.ListWidth {
		return
	}
	if err := v.services.SaveUIState(state); err != nil {
		v.status = err.Error()
		return
	}
	v.state = state
}

func (v *runtimeView) flushNote() error {
	if v.requests != nil {
		v.requests.CancelNote()
	}
	if v.selected == nil || v.selected.Note == v.note {
		return nil
	}
	if err := v.services.API().SaveNote(v.selected.ID, v.note); err != nil {
		v.noteError = err.Error()
		v.noteOpen = true
		return err
	}
	v.noteError = ""
	v.selected.Note = v.note
	for i := range v.items {
		if v.items[i].ID == v.selected.ID {
			v.items[i].Note = v.note
		}
	}
	if v.requests != nil {
		v.requests.CancelSearch()
		v.loadItems(false)
	}
	return nil
}

func (v *runtimeView) render(c *ui.Context) {
	v.renderFeedback(c)
	ui.Column(c).Fill().MinHeight(0).Children(func() {
		if v.interactions.focusMode {
			v.readerPane(c)
			return
		}
		panes := func() {
			list := max(listMinWidth, v.list)
			split := ui.Split(c, &list, func() {
				v.articleList(c)
			}, func() {
				v.readerPane(c)
			}).Fill().MinHeight(0)
			if split.Changed() {
				v.list = max(listMinWidth, list)
			}
		}
		motion := ui.Box(c.Key("sidebar-motion")).Width(0).Height(0)
		target := float32(1)
		if v.state.SidebarCollapsed {
			target = 0
		}
		progress := motion.AnimateWith("visibility", target, 200*time.Millisecond, ui.EaseInOut)
		if v.state.SidebarCollapsed && progress < 0.001 {
			panes()
		} else {
			shown := max(sidebarMinWidth, v.sidebar) * progress
			split := ui.Split(c.Key("sidebar-split"), &shown, func() {
				if v.state.SidebarCollapsed {
					return
				}
				v.subscriptionSidebar(c)
			}, panes).Fill().MinHeight(0)
			if split.Changed() && !v.state.SidebarCollapsed && progress > 0.999 {
				v.sidebar = max(sidebarMinWidth, shown)
			}
		}
	})
	v.saveLayout()
}

func (v *runtimeView) fontControls(c *ui.Context) {
	// The fallback settings overlay shares the main window's viewport.
	showFeedback := func(key string, parameters map[string]string) {
		v.showFontMessage(key, parameters)
		v.showMessage(key, parameters)
	}
	v.installedFontControls(c)
	shellButton(c, v.text("settings.fonts.title")).Disabled(v.fontLoading).OnClick(func() {
		v.fontLoading = true
		v.fonts = nil
		showFeedback("settings.fonts.loading", nil)
		v.requests.FontCatalog(func(catalog *api.FontCatalog, err error) {
			v.fontLoading = false
			if err != nil {
				v.fontError = err.Error()
				v.status = err.Error()
				return
			}
			v.fonts = catalog.Fonts
			showFeedback("native.fontCount", map[string]string{"count": strconv.Itoa(len(v.fonts))})
		})
	})
	shellButton(c, v.text("native.cancelFont")).Disabled(!v.fontLoading).OnClick(func() { v.requests.CancelFont(); v.fontLoading = false; showFeedback("native.fontCanceled", nil) })
	for _, font := range v.fonts {
		shellButton(c.Key(font.ID), i18n.Text(v.settings.Language, "native.installFont", map[string]string{"name": font.Name})).Disabled(v.fontLoading).OnClick(func() {
			v.fontLoading = true
			showFeedback("native.installingFont", map[string]string{"name": font.Name})
			v.requests.DownloadFont(font.ID, func(err error) {
				v.fontLoading = false
				if err != nil {
					v.fontError = err.Error()
					v.status = err.Error()
				} else {
					v.reloadReaderFonts()
					if v.fontError == "" {
						showFeedback("native.installedFont", map[string]string{"name": font.Name})
					}
				}
			})
		})
	}
}

func (v *runtimeView) showFontMessage(key string, parameters map[string]string) {
	v.fontError = ""
	v.fontFeedback = feedbackMessage{key: key, parameters: parameters}
	v.fontFeedbackRevision++
}

func (v *runtimeView) fontStatusText() string {
	if v.fontError != "" {
		return v.fontError
	}
	if v.fontFeedback.key == "" {
		return ""
	}
	return i18n.Text(v.settings.Language, v.fontFeedback.key, v.fontFeedback.parameters)
}
