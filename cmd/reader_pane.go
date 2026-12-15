package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/clip-rss/clip/internal/reading"
	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) readerPane(c *ui.Context) {
	if v.readerReflow {
		v.preserveReaderPosition(c)
		v.readerReflow = false
	}
	v.applyReaderMedia(c)
	background := v.settings.ReaderBackground
	if v.interactions.focusMode {
		background = v.settings.FocusBackground
	}
	if background == "default" || background == "" {
		background = v.settings.Theme
	}
	theme := v.shellTheme(background, c.Theme().Dark)
	ui.Themed(c, &theme).Fill().MinWidth(0).MinHeight(0).Children(func() {
		ui.Column(c).Fill().MinWidth(0).MinHeight(0).Background(theme.Background).Children(func() {
			if v.selected == nil && !v.selectionLoading {
				// The reader toolbar stays visible without a selection so the
				// search entry and window drag strip remain reachable.
				v.readerToolbar(c)
				v.readerMessage(c, "reader.empty")
				return
			}
			if v.selectionLoading {
				v.readerToolbar(c)
				v.readerMessage(c, "reader.loadingContent")
				return
			}
			v.prepareReader()
			scroller := ui.Scroll(c.Key("reader-scroll")).FillWidth().Grow(1).MinHeight(0).
				Label(v.text("native.readerPane")).TrackScroll(&v.readerScroll).ScrollbarInsets(readerToolbarHeight, 0, 0)
			scroller.Children(func() {
				// Sticky reserves the toolbar's initial room and paints it after
				// the scrolling document, so its glass samples the article below.
				ui.Column(c).FillWidth().Children(func() {
					v.readerToolbar(c).Sticky().Top(0)
					if strings.TrimSpace(v.reader.source) == "" {
						ui.Column(c).FillWidth().Padding(48, 24).Center().Children(func() {
							ui.Text(c, v.text("reader.noContent")).Wrap().Italic().TextColor(theme.TextMuted)
						})
						return
					}
					_, _, width, _ := v.readerTypography()
					ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
						article := ui.Column(c.Key("reading-document")).FillWidth().MaxWidth(width).Shrink(0).
							Padding(24, 24, 64).Selectable().FontSize(16).LineHeight(1.8)
						article.Children(func() {
							v.readerArticleHeader(c)
							v.aiSummaryCard(c)
							size, line, _, font := v.readerTypography()
							ui.Column(c).FillWidth().Gap(size).Font(font).FontSize(size).LineHeight(line).
								Children(func() { v.readerBlocks(c, v.reader.blocks, "body") })
							hint := "reader.endOfContent"
							if v.showSummary && strings.TrimSpace(v.selected.FullContent) != "" {
								hint = "reader.fullText.summaryOnly"
							}
							ui.Text(c, v.text(hint)).FillWidth().Margin(40, 0, 0).Padding(16, 0, 0).
								BorderWidth(1, 0, 0).BorderColor(theme.Border).FontSize(12).Italic().TextAlign(ui.Center).TextColor(theme.TextMuted)
						})
					})
				})
			})
			v.readerHeight = max(0, scroller.Bounds().H-readerToolbarHeight)
			if width := scroller.Bounds().W; width > 0 {
				if v.readerWidth != 0 && v.readerWidth != width {
					v.preserveReaderPosition(c)
				}
				v.readerWidth = width
			}
			if v.interactions.focusMode {
				v.readerFocusNavigation(c)
			}
			if v.noteOpen {
				v.readerNotePanel(c)
			}
		})
	})
	v.readerLightbox(c)
}

func (v *runtimeView) readerMessage(c *ui.Context, key string) {
	ui.Column(c).Fill().Center().Label(v.text("native.readerPane")).Children(func() {
		e := ui.Text(c, v.text(key)).Wrap().FontSize(16).Italic().TextAlign(ui.Center).TextColor(c.Theme().TextMuted)
		if key == "reader.loadingContent" {
			e.Role(ui.RoleStatus)
		}
	})
}

func (v *runtimeView) readerArticleHeader(c *ui.Context) {
	item := v.selected
	_, _, _, font := v.readerTypography()
	ui.Text(c, item.Title).FillWidth().Wrap().Font(font).FontSize(24).Bold().LineHeight(1.3).Margin(0, 0, 12)
	meta := []string{}
	if item.Author != "" {
		meta = append(meta, item.Author)
	}
	if !item.PublishedAt.IsZero() {
		meta = append(meta, relativeTime(v.settings.Language, item.PublishedAt, time.Now()))
	}
	for _, feed := range v.feeds {
		if feed.ID == item.FeedID && feed.Title != "" {
			meta = append(meta, feed.Title)
			break
		}
	}
	if len(meta) > 0 {
		ui.Text(c, strings.Join(meta, " · ")).Wrap().FontSize(14).TextColor(c.Theme().TextMuted)
	}
	var tags []string
	_ = json.Unmarshal([]byte(item.Categories), &tags)
	if len(tags) > 0 {
		ui.Row(c).FillWidth().Wrap().Gap(6).Margin(10, 0, 0).Children(func() {
			for i, tag := range tags {
				ui.Text(c.Key(strconv.Itoa(i)), tag).MaxWidth(220).SingleLine().Tooltip(tag).Padding(2, 8).
					Radius(99).Border(1, c.Theme().Border).Background(c.Theme().Surface).FontSize(12).TextColor(c.Theme().TextMuted)
			}
		})
	}
	ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border).Margin(16, 0, 24)
}

func (v *runtimeView) readerTypography() (size, line, width float32, font string) {
	s := v.settings
	family, fontSize, lineHeight := s.ReaderFontFamily, s.ReaderFontSize, s.ReaderLineHeight
	readingWidth := s.ReaderWidth
	if v.interactions.focusMode {
		family, fontSize, lineHeight = s.FocusFontFamily, s.FocusFontSize, s.FocusLineHeight
		readingWidth = s.FocusWidth
		if readingWidth == "" {
			readingWidth = "800"
		}
	}
	width = 640
	if readingWidth == "800" {
		width = 800
	} else if readingWidth == "full" {
		width = 100000
	}
	if fontSize == 0 {
		fontSize = 16
	}
	if lineHeight == 0 {
		lineHeight = 1.8
	}
	size, line = float32(max(10, min(32, fontSize))), float32(lineHeight)
	font = v.readerFontFamily(family)
	return
}

func (v *runtimeView) readerNotePanel(c *ui.Context) {
	ui.Column(c.Key("reader-note-panel")).FillWidth().Height(220).Shrink(0).
		BorderWidth(1, 0, 0).BorderColor(c.Theme().Border).Children(func() {
		ui.Row(c).FillWidth().Height(34).Shrink(0).Padding(0, 8, 0, 16).AlignItems(ui.Center).
			BorderWidth(0, 0, 1).BorderColor(c.Theme().Border).Children(func() {
			ui.Text(c, v.text("note.title")).FontSize(13).Bold().Grow(1)
			articleIconButton(c, clearIcon).Label(v.text("reader.toolbar.closeNote")).Tooltip(v.text("reader.toolbar.closeNote")).OnClick(func() {
				if err := v.flushNote(); err != nil {
					v.status = err.Error()
					return
				}
				v.noteOpen = false
			})
		})
		ui.TextArea(c.Key("article-note"), &v.note).FillWidth().Grow(1).MinHeight(0).Padding(12, 16).
			Label(v.text("note.placeholder")).Placeholder(v.text("note.placeholder")).Font("Consolas").FontSize(14).LineHeight(1.7).OnChange(v.noteChanged)
		if v.noteError != "" {
			ui.Row(c).FillWidth().Gap(8).Padding(4, 16).Children(func() {
				ui.Text(c, v.noteError).Wrap().Grow(1).FontSize(12).TextColor(c.Theme().Danger).Role(ui.RoleAlert)
				shellButton(c, v.text("native.retry")).OnClick(func() { _ = v.flushNote() })
				shellButton(c, v.text("native.cancel")).OnClick(func() {
					v.note = v.selected.Note
					v.noteError = ""
				})
			})
		}
	})
}

func (v *runtimeView) noteChanged() {
	if v.requests == nil || v.selected == nil {
		return
	}
	id := v.selected.ID
	v.requests.DebounceNote(func() {
		if v.selected != nil && v.selected.ID == id {
			_ = v.flushNote()
		}
	})
}

func (v *runtimeView) fullTextAction() {
	item := v.selected
	if item == nil || v.fullLoading {
		return
	}
	mode := reading.FullTextMode(item.Content, item.FullContent, false, v.showSummary)
	if mode == "done" {
		return
	}
	if mode == "full" || mode == "summary" {
		v.showSummary = !v.showSummary
		return
	}
	if v.requests == nil {
		return
	}
	v.fullLoading = true
	id := item.ID
	v.requests.FullContent(id, func(content string, err error) {
		v.fullLoading = false
		if v.selected == nil || v.selected.ID != id {
			return
		}
		if err != nil {
			v.status = err.Error()
			return
		}
		v.selected.FullContent, v.showSummary = content, false
		v.status = ""
	})
}
