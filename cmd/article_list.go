package main

import (
	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

var articleFilters = [...]string{"all", "unread", "read", "starred", "hasNote", "today"}

// articleBackToTopOffset is how far the list scrolls before the floating
// back-to-top button shows. A few rows keep short lists free of the button.
const articleBackToTopOffset float32 = 320

func (v *runtimeView) sortedItems() []store.Item {
	items := append([]store.Item(nil), v.items...)
	timestamp := func(item store.Item) time.Time {
		if v.interactions.filter == "read" {
			if item.ReadAt != nil {
				return *item.ReadAt
			}
			return time.Time{}
		}
		return item.PublishedAt
	}
	sort.SliceStable(items, func(i, j int) bool {
		if v.interactions.oldestFirst {
			return timestamp(items[i]).Before(timestamp(items[j]))
		}
		return timestamp(items[i]).After(timestamp(items[j]))
	})
	return items
}

// articleListToolbar is the article column's own toolbar. The scope title
// takes the room that the collapsed sidebar frees; filter, sort and batch
// actions stay on the right. Search lives in the reader toolbar. With liquid
// glass enabled it carries the reader toolbar's material and floats above the
// scrolling rows, so the list top matches the article top.
func (v *runtimeView) articleListToolbar(c *ui.Context, glassBar bool) {
	_, left := v.columnToolbarInsets(c, "list")
	order := "newest"
	if v.interactions.oldestFirst {
		order = "oldest"
	}
	filter := v.interactions.filter
	if filter == "" {
		filter = "all"
	}
	toolbar := ui.Row(c.Key("article-list-toolbar")).FillWidth().Height(shellToolbarHeight).Shrink(0).
		Padding(8, 12, 8, left+8).Gap(4).AlignItems(ui.Center).Background(c.Theme().Surface).DragWindow().
		Role(ui.RoleToolbar).Label(v.text("native.articleList"))
	if glassBar {
		// The glass is clipped back to the toolbar on every side: the shader's
		// rim and refraction must stay outside the visible band so two
		// adjacent toolbars do not draw a dark line where their edges meet.
		material := readerGlass()
		material.Interactive = false
		toolbar.Background(ui.Transparent).ZIndex(1).BorderWidth(0, 0, 1).BorderColor(c.Theme().Border)
		toolbar.Children(func() {
			toolbarGlass(c, v.glassMaterial(material), glassVerticalOverscan)
		})
	}
	toolbar.Children(func() {
		if !glassBar {
			ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(c.Theme().Border)
		}
		if v.state.SidebarCollapsed {
			v.toolbarIconButton(c.Key("sidebar-toggle"), sidebarIcon, toolbarButtonSize).Label(v.text("native.toggleSidebar")).
				Tooltip(v.text("native.toggleSidebar")).OnClick(v.toggleSidebar)
		}
		if strings.TrimSpace(v.query) != "" {
			if v.listLoading {
				ui.Text(c, v.text("native.loading")).Grow(1).FontSize(12).TextColor(c.Theme().TextMuted).Role(ui.RoleStatus)
			} else if v.listError == "" {
				ui.Text(c, i18n.Text(v.settings.Language, "article.searchResult", map[string]string{"count": strconv.Itoa(len(v.items))})).Grow(1).MinWidth(0).SingleLine().FontSize(14).FontWeight(600).TextColor(c.Theme().Text).Role(ui.RoleStatus)
			}
			return
		}
		scope := v.articleScope()
		ui.Row(c.Key("article-scope")).Grow(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
			ui.Text(c, scope).FontSize(14).FontWeight(600).Shrink(1).MinWidth(0).SingleLine().Tooltip(scope)
		})
		filterLabel := v.text("article.filter." + filter)
		filterButton := toolbarButtonBase(c.Key("article-filter")).Height(toolbarButtonSize).Padding(0, 10).Gap(6)
		styleShellGlassButton(c, filterButton, v.readerMaterial()).Label(filterLabel).Description(scope).Checked(true).
			Children(func() {
				ui.Icon(c, filterIcon).Size(16, 16)
				ui.Text(c, filterLabel).SingleLine().FontSize(12).AccessHidden(true)
			}).Menu(func(m *ui.Menu) {
			for _, option := range articleFilters {
				if m.Item(v.text("article.filter." + option)).Checked(filter == option).Chosen() {
					v.setFilter(option)
				}
			}
		})
		sortIcon := arrowDownIcon
		if v.interactions.oldestFirst {
			sortIcon = arrowUpIcon
		}
		v.toolbarIconButton(c.Key("article-sort"), sortIcon, toolbarButtonSize).Label(v.text("article.sort." + order)).
			Tooltip(v.text("article.sort.byTime") + " · " + v.text("article.sort."+order)).OnClick(func() { v.interactions.oldestFirst = !v.interactions.oldestFirst })
		v.toolbarIconButton(c.Key("article-options"), moreIcon, toolbarButtonSize).Label(v.text("native.articleActions")).Tooltip(v.text("native.articleActions")).Menu(func(m *ui.Menu) {
			if m.Item(v.text("article.actions.markAllRead")).Disabled(len(v.items) == 0 || v.listLoading || v.listError != "").Chosen() {
				v.markVisibleRead()
			}
			if m.Item(v.text("article.actions.batchStar")).Disabled(len(v.items) == 0 || v.listLoading || v.listError != "").Chosen() {
				v.starVisibleArticles()
			}
		})
	})
}

func (v *runtimeView) articleList(c *ui.Context) {
	glassBar := !v.listLoading && v.listError == "" && len(v.items) > 0 && v.translucentToolbarEnabled(c)
	ui.Column(c.Key("article-list")).Fill().MinHeight(0).Background(c.Theme().Surface).Label(v.text("native.articleList")).Description(v.articleScope()).Children(func() {
		v.articleListToolbar(c, glassBar)
		if v.listLoading {
			if len(v.items) == 0 {
				v.articleSkeleton(c)
				return
			}
			if strings.TrimSpace(v.query) == "" {
				ui.Text(c, v.text("native.loading")).Role(ui.RoleStatus)
			}
		} else if v.listError != "" {
			ui.Text(c, v.listError).Wrap().MaxLines(3).Tooltip(v.listError).Role(ui.RoleAlert).TextColor(c.Theme().Danger)
			shellButton(c, v.text("settings.fonts.retry")).OnClick(v.search)
		} else if len(v.items) == 0 {
			ui.Column(c.Key("article-empty")).Fill().MinHeight(0).Gap(16).Center().Clip().Children(func() {
				ui.Icon(c, articleEmptyIcon).Width(96).Height(96).Shrink(0).TextColor(c.Theme().Border)
				ui.Text(c, v.emptyArticlesText()).Wrap().MaxLines(3).Tooltip(v.emptyArticlesText()).FontSize(16).TextAlign(ui.Center).Italic().TextColor(c.Theme().TextMuted).Role(ui.RoleStatus)
			})
			return
		}
		items := v.sortedItems()
		queryPattern := articleQueryPattern(v.query)
		now := time.Now()
		v.articleListState.Key = func(i int) any { return items[i].ID }
		list := ui.List(c.Key("article-rows"), &v.articleListState, len(items), func(i int) {
			item := items[i]
			selected := v.selected != nil && v.selected.ID == item.ID
			row := ui.ButtonBase(c.Key(item.ID)).Disabled(v.listLoading || v.listError != "").FillWidth().Height(88).Padding(8, 12).AlignItems(ui.Start).Radius(0).
				BorderWidth(0, 0, 1, 0).BorderColor(c.Theme().Border).
				Label(item.Title).Selected(selected).TextColor(c.Theme().Text).Transition(shellColorMotion())
			background := articleRowBackground(c.Theme(), selected, row.Hovered())
			row.Background(background)
			if selected {
				row.TextColor(c.Theme().Accent)
			}
			showActions := row.Hovered() || row.FocusWithin()
			row.OnClick(func() { v.selectArticle(item.ID) }).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
					dot := c.Theme().Accent
					if item.IsRead {
						dot = ui.Transparent
					}
					ui.Box(c).Width(8).Height(8).Shrink(0).Margin(5, 0, 0).Radius(4).Background(dot)
					ui.Column(c).Grow(1).MinWidth(0).Padding(0, 16, 0, 0).Gap(2).Children(func() {
						ui.Row(c).FillWidth().Gap(8).Children(func() {
							title := articleHighlightedText(c, item.Title, queryPattern).SingleLine().Grow(1).MinWidth(0).FontSize(14).LineHeight(1.5)
							if !item.IsRead {
								title.FontWeight(600)
							}
							if strings.TrimSpace(item.Note) != "" {
								ui.Box(c).Width(14).Height(14).Shrink(0)
							}
						})
						if summary := articleSummaryText(item.Summary); summary != "" {
							articleHighlightedText(c, summary, queryPattern).FontSize(12).LineHeight(1.4).TextColor(c.Theme().TextMuted).MaxLines(2)
						}
						marks := ""
						for _, feed := range v.feeds {
							if feed.ID == item.FeedID {
								marks = feed.Title
								break
							}
						}
						ui.Row(c).FillWidth().MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
							if marks != "" {
								ui.Text(c, marks).MaxWidth(160).MinWidth(0).FontSize(12).LineHeight(1.5).TextColor(c.Theme().TextMuted).SingleLine().Tooltip(marks)
								ui.Text(c, "\u00b7").Shrink(0).FontSize(12).LineHeight(1.5).TextColor(c.Theme().TextMuted).Opacity(0.6)
							}
							ui.Text(c, relativeTime(v.settings.Language, item.PublishedAt, now)).Shrink(0).FontSize(12).LineHeight(1.5).TextColor(c.Theme().TextMuted).SingleLine()
						})
					})
				})
				if showActions || item.IsStarred {
					ui.Row(c.Key("quick-actions")).Absolute().Right(0).Top(0).Bottom(0).Padding(0, 4, 0, 24).Gap(2).AlignItems(ui.Center).
						Transition(shellFadeMotion()).
						LinearGradient(ui.LinearGradient{From: background.Alpha(0), To: background, Angle: 90, End: 0.25}).Children(func() {
						starLabel, icon := "reader.toolbar.star", starOutlineIcon
						if item.IsStarred {
							starLabel, icon = "reader.toolbar.unstar", starFilledIcon
						}
						label := v.text(starLabel)
						if !showActions {
							label = v.text("article.filter.starred")
						}
						star := articleIconButton(c.Key("quick-star"), icon).Label(label).Tooltip(v.text(starLabel))
						if item.IsStarred {
							star.TextColor(c.Theme().Accent)
						}
						star.OnClick(func() { v.toggleArticleStar(item.ID) })
					})
				}
				if strings.TrimSpace(item.Note) != "" {
					ui.Icon(c, noteIcon).Absolute().Right(12).Top(8).Width(14).Height(14).TextColor(c.Theme().TextMuted).Label(v.text("note.title")).Tooltip(v.text("note.title"))
				}
			})
		}).Fill().TrackScroll(&v.articleScroll)
		if glassBar {
			// Keep rows scrolling under the floating glass toolbar, exactly as
			// the reader scroller does, so its material refracts the content.
			const glassBarHeight = shellToolbarHeight + 8
			list.Absolute().Top(0).Bottom(0).Left(0).Right(0).Padding(shellToolbarHeight, 0, 0).ScrollbarInsets(glassBarHeight, 0, 0)
		}
		v.articleBackToTop(c)
	})
}

// articleBackToTop floats a glass button over the list once the rows have
// scrolled a few rows down, so returning to the newest articles takes one
// click from anywhere below.
func (v *runtimeView) articleBackToTop(c *ui.Context) {
	if v.articleScroll.Y < articleBackToTopOffset {
		return
	}
	label := v.text("native.backToTop")
	ui.Row(c.Key("article-back-to-top")).Absolute().Right(16).Bottom(16).ZIndex(2).
		Transition(shellFadeMotion()).Children(func() {
		button := toolbarButtonBase(c.Key("article-back-to-top-button")).Size(40, 40)
		// Same material as the reader column's top toolbar: Clear, not the
		// Regular glass used by compact controls.
		styleShellGlassButton(c, button, v.glassMaterial(glass.Glass{Style: glass.Clear})).Label(label).Tooltip(label).
			OnClick(func() { v.articleScroll.ScrollTo(0, 0, ui.Smooth) }).Children(func() {
			ui.Icon(c, arrowUpIcon).Size(16, 16)
		})
	})
}

func articleRowBackground(theme *ui.Theme, selected, hovered bool) ui.Color {
	if selected {
		load := float32(0.05)
		if hovered {
			load = 0.08
		}
		return theme.Surface.Mix(theme.Accent, load)
	}
	if hovered {
		return theme.SurfaceHover
	}
	return theme.Surface
}

func (v *runtimeView) articleScope() string {
	if v.feedID != 0 {
		for _, feed := range v.feeds {
			if feed.ID == v.feedID {
				return feed.Title
			}
		}
	}
	if v.categoryID == -1 {
		return v.text("sidebar.feedError")
	}
	if v.categoryID != 0 {
		for _, category := range v.categories {
			if category.ID == v.categoryID {
				return category.Name
			}
		}
	}
	return v.text("sidebar.allArticles")
}

func (v *runtimeView) emptyArticlesText() string {
	if query := strings.TrimSpace(v.query); query != "" {
		return i18n.Text(v.settings.Language, "article.empty.noMatch", map[string]string{"query": query})
	}
	key := map[string]string{"unread": "noUnread", "read": "noRead", "starred": "noStarred", "hasNote": "noHasNote", "today": "noToday"}[v.interactions.filter]
	if key == "" {
		key = "noArticles"
	}
	return v.text("article.empty." + key)
}
