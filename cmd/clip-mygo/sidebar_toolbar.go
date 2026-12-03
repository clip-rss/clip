package main

import (
	"strconv"

	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
	"github.com/egoist/mygo/ui"
)

const (
	sidebarHeaderHeight float32 = 28
	sidebarHeaderGap    float32 = 4
	sidebarTopHeight            = shellToolbarHeight + sidebarHeaderHeight + sidebarHeaderGap
	sidebarBlurHeight           = sidebarTopHeight + 8
)

func (v *runtimeView) subscriptionSidebar(c *ui.Context) {
	blur := v.progressiveToolbarBlurEnabled(c)
	ui.Column(c.Key("subscription-sidebar")).Fill().MinHeight(0).Children(func() {
		ui.Column(c.Key("sidebar-scroll-region")).FillWidth().Grow(1).MinHeight(0).Children(func() {
			top := ui.Column(c.Key("sidebar-top")).FillWidth().Shrink(0)
			if blur {
				top.ZIndex(1)
			}
			top.Children(func() {
				toolbar := v.sidebarToolbar(c)
				if blur {
					toolbar.Background(ui.Transparent)
				}
				v.sidebarHeader(c)
			})

			inset := float32(0)
			scroll := ui.Scroll(c.Key("feed-sidebar")).FillWidth().Grow(1).MinHeight(0).Label(v.text("sidebar.title"))
			if blur {
				inset = sidebarTopHeight
				scroll.Absolute().Top(0).Bottom(0).Left(0).Right(0).ScrollbarInsets(sidebarBlurHeight, 0, 0)
			}
			scroll.Children(func() {
				ui.Column(c).FillWidth().Padding(inset+12, 8, 0).Children(func() { v.feedTree(c) })
			})

			if blur {
				progressiveToolbarBackdrop(c.Key("sidebar-blur"), sidebarBlurHeight)
			}
		})
		v.sidebarFooter(c)
	})
}

// sidebarToolbar is the subscription column's own toolbar: window controls
// on the left, then the tree title and its actions. It replaces the global
// toolbar that used to span all three columns.
func (v *runtimeView) sidebarToolbar(c *ui.Context) ui.Element {
	_, left := v.columnToolbarInsets(c, "sidebar")
	diameter, gap := toolbarButtonSize, float32(4)
	if v.multiSelect && max(sidebarMinWidth, v.sidebar)-left < 224 {
		diameter, gap = 24, 3
	}
	return ui.Row(c.Key("sidebar-toolbar")).FillWidth().Height(shellToolbarHeight).Shrink(0).
		Padding(8, 8, 8, left+8).Gap(gap).AlignItems(ui.Center).Background(c.Theme().Surface).DragWindow().
		Role(ui.RoleToolbar).Label(v.text("native.subscriptionToolbar")).Children(func() {
		v.toolbarIconButton(c.Key("sidebar-toggle"), sidebarIcon, toolbarButtonSize).Label(v.text("native.toggleSidebar")).
			Tooltip(v.text("native.toggleSidebar")).OnClick(v.toggleSidebar)
		ui.Box(c).Grow(1)
		if v.multiSelect {
			count := strconv.Itoa(len(v.selectedFeeds))
			label := i18n.Text(v.settings.Language, "sidebar.batchDelete.button", map[string]string{"count": count})
			ui.Text(c, count).SingleLine().Shrink(1).MinWidth(0).FontSize(12).TextColor(c.Theme().TextMuted).AccessHidden(true)
			v.toolbarIconButton(c.Key("feed-tree-delete"), deleteIcon, diameter).Label(label).Tooltip(label).
				Disabled(len(v.selectedFeeds) == 0).OnClick(func() { v.confirmFeedBatch(false) })
			cancel := v.text("sidebar.batchDelete.cancel")
			v.toolbarIconButton(c.Key("feed-tree-cancel"), clearIcon, diameter).Label(cancel).Tooltip(cancel).OnClick(func() {
				v.multiSelect = false
				v.selectedFeeds = nil
			})
		}
		v.toolbarIconButton(c.Key("feed-tree-sort"), sortIcon, diameter).Label(v.text("sidebar.sort.title")).Tooltip(v.text("sidebar.sort.title")).Menu(func(m *ui.Menu) {
			for _, order := range []string{"default", "created", "unreadAsc", "unreadDesc"} {
				if m.Item(v.text("sidebar.sort." + order)).Checked(v.state.FeedSort == order || v.state.FeedSort == "" && order == "default").Chosen() {
					v.state.FeedSort = order
					if err := v.services.SaveUIState(v.state); err != nil {
						v.status = err.Error()
					}
				}
			}
		})
		options := v.toolbarIconButton(c.Key("feed-tree-add"), plusIcon, diameter).
			Material(v.tintedButtonMaterial(c.Theme().Accent)).TextColor(c.Theme().AccentText).
			Bind(&v.interactions.addTrigger).Label(v.text("sidebar.addMenu")).Tooltip(v.text("sidebar.addMenu")).Menu(func(m *ui.Menu) {
			if m.Item(v.text("sidebar.contextMenu.newFolder")).Chosen() {
				v.editTree("new", 0, 0)
			}
			if m.Item(v.text("sidebar.contextMenu.addFeed")).Chosen() {
				v.openAddFeed()
			}
		})
		if !v.treeEdit.open && v.treeEdit.restoreFocus && v.treeEdit.kind == "new" {
			options.Focus()
			v.treeEdit.restoreFocus = false
		}
	})
}

// sidebarHeader shows the subscription column's title with its feed count
// above the scrollable tree, mirroring the retained React header rather than
// sharing the toolbar row with the window and action controls.
func (v *runtimeView) sidebarHeader(c *ui.Context) {
	title := v.text("sidebar.title") + "(" + strconv.Itoa(len(v.feeds)) + ")"
	ui.Row(c.Key("sidebar-header")).FillWidth().Height(sidebarHeaderHeight).Shrink(0).Padding(0, 8).Margin(0, 0, sidebarHeaderGap).Children(func() {
		ui.Text(c, title).FontSize(14).Bold().Grow(1).MinWidth(0).SingleLine().TextColor(c.Theme().Text).Tooltip(title)
	})
}
