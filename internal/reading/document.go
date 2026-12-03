// Package reading converts feed HTML to a read-only document. It has no UI,
// player, downloader or database dependency; view state belongs to its consumer.
package reading

import (
	"net/url"
	"strings"
)

type Span struct {
	Text                                   string
	Weight                                 int
	Italic, Underline, Strikethrough, Code bool
}

type Block struct {
	Kind, Text                        string
	Depth, QuoteDepth                 int
	Prefix                            string
	Spans                             []Span
	Cells, Blocks                     []Block
	ColSpan, RowSpan, Table, RowGroup int
	URL, BaseURL                      string
	Links                             map[int]string
	Anchors                           []string
}

// Body follows the retained reader's full-content-first rule. Summary mode
// refers to the RSS content, never the list's plain-text Summary field.
func Body(content, fullContent string, showSummary bool) string {
	if !showSummary && strings.TrimSpace(fullContent) != "" {
		return fullContent
	}
	return content
}

func FullTextMode(content, fullContent string, loading, showSummary bool) string {
	if loading {
		return "fetching"
	}
	if strings.TrimSpace(fullContent) == "" {
		return "fetch"
	}
	if strings.TrimSpace(content) == "" {
		return "done"
	}
	if showSummary {
		return "summary"
	}
	return "full"
}

// BaseURL removes only the fragment; queries remain part of article identity.
func BaseURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String()
}

func baseArgument(bases []string) string {
	if len(bases) > 0 {
		return BaseURL(bases[0])
	}
	return ""
}
