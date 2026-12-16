package main

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/gear.svg
var gearSVG []byte

var gearIcon = ui.MustParseSVG(gearSVG)

// Copied from the retained ArticleList/EmptyState illustration.
//
//go:embed assets/article-empty.svg
var articleEmptySVG []byte

var articleEmptyIcon = ui.MustParseSVG(articleEmptySVG)

// SVG assets below are copied from the retained Sidebar/ArticleList components.
//
//go:embed assets/folder.svg
var folderSVG []byte

var folderIcon = ui.MustParseSVG(folderSVG)

//go:embed assets/globe.svg
var globeSVG []byte

var globeIcon = ui.MustParseSVG(globeSVG)

//go:embed assets/inbox.svg
var inboxSVG []byte

var inboxIcon = ui.MustParseSVG(inboxSVG)

//go:embed assets/refresh.svg
var refreshSVG []byte

var refreshIcon = ui.MustParseSVG(refreshSVG)

//go:embed assets/sort.svg
var sortSVG []byte

var sortIcon = ui.MustParseSVG(sortSVG)

//go:embed assets/chevron.svg
var chevronSVG []byte

var chevronIcon = ui.MustParseSVG(chevronSVG)

//go:embed assets/arrowDown.svg
var arrowDownSVG []byte

var arrowDownIcon = ui.MustParseSVG(arrowDownSVG)

//go:embed assets/arrowUp.svg
var arrowUpSVG []byte

var arrowUpIcon = ui.MustParseSVG(arrowUpSVG)

//go:embed assets/more.svg
var moreSVG []byte

var moreIcon = ui.MustParseSVG(moreSVG)

//go:embed assets/chevronDown.svg
var chevronDownSVG []byte

var chevronDownIcon = ui.MustParseSVG(chevronDownSVG)

//go:embed assets/check.svg
var checkSVG []byte

var checkIcon = ui.MustParseSVG(checkSVG)

//go:embed assets/globe-browser.svg
var globeBrowserSVG []byte

var globeBrowserIcon = ui.MustParseSVG(globeBrowserSVG)

//go:embed assets/star.svg
var starOutlineSVG []byte

var starOutlineIcon = ui.MustParseSVG(starOutlineSVG)

//go:embed assets/question-mark-circled.svg
var questionMarkSVG []byte

var questionMarkIcon = ui.MustParseSVG(questionMarkSVG)

//go:embed assets/check-circled.svg
var checkCircledSVG []byte

var checkCircledIcon = ui.MustParseSVG(checkCircledSVG)

//go:embed assets/radiobutton.svg
var radiobuttonSVG []byte

var radiobuttonIcon = ui.MustParseSVG(radiobuttonSVG)

// Stepper +/− glyphs used by the composite number input.
//
//go:embed assets/plus.svg
var plusSVG []byte

var plusGlyphIcon = ui.MustParseSVG(plusSVG)

//go:embed assets/minus.svg
var minusSVG []byte

var minusGlyphIcon = ui.MustParseSVG(minusSVG)

// Exit-focus icon (four arrows pointing inward), shown while focus mode is on.
//
//go:embed assets/exit-full-screen.svg
var exitFullScreenSVG []byte

var exitFullScreenIcon = ui.MustParseSVG(exitFullScreenSVG)

// Reader-toolbar action icons from the retained frontend set.
//
//go:embed assets/pencil-1.svg
var pencilSVG []byte

var pencilIcon = ui.MustParseSVG(pencilSVG)

//go:embed assets/target.svg
var targetSVG []byte

var targetIcon = ui.MustParseSVG(targetSVG)

//go:embed assets/letter-case-capitalize.svg
var letterCaseSVG []byte

var letterCaseIcon = ui.MustParseSVG(letterCaseSVG)

//go:embed assets/magnifying-glass.svg
var magnifierSVG []byte

var magnifierIcon = ui.MustParseSVG(magnifierSVG)

//go:embed assets/star-filled.svg
var starFilledSVG []byte

var starFilledIcon = ui.MustParseSVG(starFilledSVG)

// Hover affordance hinting that a sidebar feed row can be dragged.
//
//go:embed assets/drag-handle-dots-2.svg
var dragHandleSVG []byte

var dragHandleIcon = ui.MustParseSVG(dragHandleSVG)

// Settings sidebar pages, one icon per page in the order the pages show.
//
//go:embed assets/setting-cog.svg
var settingCogSVG []byte

var settingCogIcon = ui.MustParseSVG(settingCogSVG)

//go:embed assets/setting-book-open-text.svg
var settingBookSVG []byte

var settingBookIcon = ui.MustParseSVG(settingBookSVG)

//go:embed assets/setting-palette.svg
var settingPaletteSVG []byte

var settingPaletteIcon = ui.MustParseSVG(settingPaletteSVG)

//go:embed assets/setting-bell.svg
var settingBellSVG []byte

var settingBellIcon = ui.MustParseSVG(settingBellSVG)

//go:embed assets/setting-circle-person-arms-spread.svg
var settingAccessibilitySVG []byte

var settingAccessibilityIcon = ui.MustParseSVG(settingAccessibilitySVG)

//go:embed assets/setting-waypoints.svg
var settingWaypointsSVG []byte

var settingWaypointsIcon = ui.MustParseSVG(settingWaypointsSVG)

//go:embed assets/setting-cloud-sync.svg
var settingCloudSyncSVG []byte

var settingCloudSyncIcon = ui.MustParseSVG(settingCloudSyncSVG)

//go:embed assets/setting-database-backup.svg
var settingDatabaseSVG []byte

var settingDatabaseIcon = ui.MustParseSVG(settingDatabaseSVG)

//go:embed assets/setting-sparkles.svg
var settingSparklesSVG []byte

var settingSparklesIcon = ui.MustParseSVG(settingSparklesSVG)

//go:embed assets/setting-square-chevrons-right.svg
var settingShortcutsSVG []byte

var settingShortcutsIcon = ui.MustParseSVG(settingShortcutsSVG)

//go:embed assets/setting-info.svg
var settingInfoSVG []byte

var settingInfoIcon = ui.MustParseSVG(settingInfoSVG)

// Match the existing frontend's 24-unit stroke icon vocabulary. SVGs are
// parsed once; their currentColor follows the control's semantic text color.
func shellSVG(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	plusIcon      = shellSVG(`<path d="M12 5v14M5 12h14"/>`)
	pauseIcon     = shellSVG(`<rect x="6" y="4" width="4" height="16" rx="1"/><rect x="14" y="4" width="4" height="16" rx="1"/>`)
	warningIcon   = shellSVG(`<path d="m12 3 10 18H2Z M12 9v4m0 4h.01"/>`)
	clearIcon     = shellSVG(`<path d="M18 6 6 18M6 6l12 12"/>`)
	clipboardIcon = shellSVG(`<rect x="5" y="5" width="14" height="16" rx="2"/><rect x="9" y="2" width="6" height="5" rx="1"/>`)
	sidebarIcon   = shellSVG(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/>`)
	filterIcon    = shellSVG(`<path d="M3 5h18l-7 8v5l-4 2v-7Z"/>`)
	deleteIcon    = shellSVG(`<path d="M3 6h18M8 6V3h8v3m3 0-1 15H6L5 6m5 4v7m4-7v7"/>`)
	focusIcon     = shellSVG(`<path d="M8 3H3v5m13-5h5v5M3 16v5h5m13-5v5h-5"/>`)
	noteIcon      = shellSVG(`<path d="M14 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-9M9 15l1-4L20 1l3 3-10 10Z"/>`)
	sparklesIcon  = shellSVG(`<path d="M12 3l1.9 4.6L18.5 9.5l-4.6 1.9L12 16l-1.9-4.6L5.5 9.5l4.6-1.9L12 3Z"/><path d="M19 14l.9 2.1 2.1.9-2.1.9L19 20l-.9-2.1-2.1-.9 2.1-.9L19 14Z"/>`)
	copyIcon      = shellSVG(`<rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/>`)
)

const toolbarButtonSize float32 = 32

func toolbarButtonBase(c *ui.Context) ui.Element {
	button := ui.ButtonBase(c).TextColor(c.Theme().TextMuted)
	if button.Hovered() {
		button.TextColor(c.Theme().Text)
	}
	return button
}

func (v *runtimeView) toolbarIconButton(c *ui.Context, icon *ui.SVG, diameter float32) ui.Element {
	button := toolbarButtonBase(c).Size(diameter, diameter)
	return styleShellGlassButton(c, button, v.readerMaterial()).Children(func() {
		ui.Icon(c, icon).Size(16, 16)
	})
}

func readerActionBase(c *ui.Context) ui.Element {
	button := ui.ButtonBase(c).Size(32, 32).Padding(7).Radius(shellButtonRadius).
		Background(ui.Transparent).TextColor(c.Theme().TextMuted).Transition(shellColorMotion())
	if button.Hovered() {
		button.Background(c.Theme().Accent.Alpha(0.1)).TextColor(c.Theme().Text)
	}
	return shellButtonMotion(button, shellPressScale)
}

// Article actions float over the row, without the toolbar button's border.
func articleIconButton(c *ui.Context, icon *ui.SVG) ui.Element {
	button := ui.ButtonBase(c).Width(28).Height(28).Padding(5).Radius(shellButtonRadius).
		Background(ui.Transparent).TextColor(c.Theme().TextMuted).Transition(shellColorMotion())
	if button.Hovered() {
		button.Background(c.Theme().SurfaceHover).TextColor(c.Theme().Text)
	}
	return button.Children(func() { ui.Icon(c, icon).Width(16).Height(16) })
}
