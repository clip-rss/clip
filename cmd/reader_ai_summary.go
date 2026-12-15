package main

import (
	"strings"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/reading"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// aiSummaryState is the per-selection AI summary card state. Results are keyed
// by item ID so a late response for a previous article never paints over the
// current one.
type aiSummaryState struct {
	itemID    int64
	text      string
	truncated bool
	cached    bool
	loading   bool
	err       string
	visible   bool
	// model is the configured model name, shown in the card title.
	model string
	// configured reports whether the settings hold a usable endpoint; the
	// toolbar disables the action when false and points at Settings.
	configured bool
	options    *markdown.Options
}

// refreshSummaryConfig reads whether the feature is configured; called on
// selection and when settings change so the toolbar state stays current.
func (v *runtimeView) refreshSummaryConfig() {
	if v.services == nil || v.services.Business.Summary == nil {
		return
	}
	cfg, configured, err := v.services.Business.Summary.SummaryConfig()
	v.ai.configured = configured && err == nil
	v.ai.model = ""
	if v.ai.configured {
		v.ai.model = cfg.Model
	}
}

// toggleAISummary is the toolbar action: show a cached/open card, regenerate,
// or collapse. The first click on an open card collapses it.
func (v *runtimeView) toggleAISummary() {
	item := v.selected
	if item == nil {
		return
	}
	if v.ai.visible && v.ai.itemID == item.ID {
		v.ai.visible = false
		return
	}
	v.ai.visible = true
	if v.ai.itemID == item.ID && v.ai.text != "" {
		// Already generated for this article: reveal without a new request.
		return
	}
	v.generateAISummary(false)
}

func (v *runtimeView) generateAISummary(force bool) {
	item := v.selected
	if item == nil || v.requests == nil {
		return
	}
	if !v.ai.configured {
		v.status = v.text("reader.ai.notConfigured")
		return
	}
	id := item.ID
	v.ai.itemID, v.ai.loading, v.ai.err = id, true, ""
	v.ai.visible = true
	v.requests.Summary(id, force, func(result api.SummarizeResult, err error) {
		v.ai.loading = false
		if v.selected == nil || v.selected.ID != id {
			return
		}
		if err != nil {
			v.ai.err = err.Error()
			return
		}
		v.ai.text, v.ai.truncated, v.ai.cached = strings.TrimSpace(result.Text), result.Truncated, result.Cached
		v.ai.err = ""
	})
}

// trackAISelection resets the card when the selection changes so a summary
// never outlives the article it belongs to.
func (v *runtimeView) trackAISelection(id int64) {
	if v.ai.itemID != 0 && v.ai.itemID != id {
		v.resetAISummary()
	}
}

// resetAISummary clears per-article card state but keeps the configuration
// flags that describe the app rather than the article.
func (v *runtimeView) resetAISummary() {
	v.ai = aiSummaryState{configured: v.ai.configured, model: v.ai.model}
}

// aiSummaryCard renders the summary below the article header and above the
// body. It renders nothing when there is no visible card for the current item.
func (v *runtimeView) aiSummaryCard(c *ui.Context) {
	item := v.selected
	if item == nil || !v.ai.visible || v.ai.itemID != item.ID {
		return
	}
	theme := c.Theme()
	ui.Column(c.Key("ai-summary")).FillWidth().Gap(8).Margin(0, 0, 20).Padding(14, 16).
		Background(theme.Surface).Border(1, theme.Border).Radius(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, sparklesIcon).Size(15, 15).TextColor(theme.Accent)
			title := v.text("reader.ai.title")
			if v.ai.model != "" {
				title += " · " + v.ai.model
			}
			ui.Text(c, title).FontSize(13).Bold().Grow(1).SingleLine()
			if v.ai.cached {
				ui.Text(c, v.text("reader.ai.cached")).FontSize(11).TextColor(theme.TextMuted)
			}
			v.aiCardButton(c, "copy", copyIcon, func() {
				c.WriteClipboard(v.ai.text)
				v.status = v.text("reader.ai.copied")
			}).Disabled(v.ai.text == "")
			v.aiCardButton(c, "regenerate", refreshIcon, func() { v.generateAISummary(true) }).Disabled(v.ai.loading)
			v.aiCardButton(c, "close", clearIcon, func() { v.ai.visible = false })
		})
		switch {
		case v.ai.loading:
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				v.loadingIndicator(c).Size(14, 14)
				ui.Text(c, v.text("reader.ai.loading")).FontSize(13).TextColor(theme.TextMuted)
			})
		case v.ai.err != "":
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, v.ai.err).Wrap().Grow(1).FontSize(13).TextColor(theme.Danger).Role(ui.RoleAlert)
				shellButton(c, v.text("native.retry")).OnClick(func() { v.generateAISummary(true) })
			})
		case v.ai.text != "":
			v.aiMarkdown(c)
			if v.ai.truncated {
				ui.Text(c, v.text("reader.ai.truncated")).FontSize(12).Italic().TextColor(theme.TextMuted)
			}
		default:
			// Reachable if configuration disappeared while the card stayed open.
			ui.Text(c, v.text("reader.ai.notConfigured")).Wrap().FontSize(13).TextColor(theme.TextMuted)
		}
	})
}

func (v *runtimeView) aiCardButton(c *ui.Context, key string, icon *ui.SVG, action func()) ui.Element {
	label := v.text("reader.ai." + key)
	return readerToolbarButtonBase(c.Key("ai-"+key), false).Label(label).Tooltip(label).OnClick(action).Children(func() {
		ui.Icon(c, icon).Size(14, 14)
	})
}

// aiSummaryTooltip points an unconfigured AI button at Settings.
func (v *runtimeView) aiSummaryTooltip(c *ui.Context, button ui.Element) {
	if v.ai.configured {
		return
	}
	label := v.text("reader.ai.action") + " · " + v.text("reader.ai.notConfigured")
	button.Tooltip(label).Description(v.text("reader.ai.notConfigured"))
}

// aiMarkdown renders the model output through the markdown view, never as raw
// HTML, and routes links through the same opener the reader uses.
func (v *runtimeView) aiMarkdown(c *ui.Context) {
	base := reading.BaseURL(v.selected.URL)
	if v.ai.options == nil {
		v.ai.options = &markdown.Options{}
	}
	options := v.ai.options
	theme := markdown.DefaultTheme(c.Theme())
	theme.FontSize, theme.LineHeight = 14, 1.7
	options.Theme = theme
	options.OnLink = func(raw string) {
		if url := reading.ResolveURL(raw, base, false); url != "" {
			c.OpenURL(url)
		}
	}
	markdown.View(c, v.ai.text, options).FillWidth()
}
