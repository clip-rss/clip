package main

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// Match the retained literal, case-insensitive, whitespace-separated query.
func articleQueryPattern(query string) *regexp.Regexp {
	tokens := strings.FieldsFunc(query, func(r rune) bool {
		return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r)
	})
	if len(tokens) == 0 {
		return nil
	}
	for i := range tokens {
		tokens[i] = regexp.QuoteMeta(tokens[i])
	}
	pattern, err := regexp.Compile("(?i)(?:" + strings.Join(tokens, "|") + ")")
	if err != nil {
		return nil
	}
	return pattern
}

func articleHighlightedText(c *ui.Context, text string, pattern *regexp.Regexp) ui.Element {
	if pattern == nil {
		return ui.Text(c, text)
	}
	matches := pattern.FindAllStringIndex(text, -1)
	if len(matches) == 0 {
		return ui.Text(c, text)
	}
	spans := make([]ui.Span, 0, len(matches)*2+1)
	start := 0
	for _, match := range matches {
		if start < match[0] {
			spans = append(spans, ui.Span{Text: text[start:match[0]]})
		}
		spans = append(spans, ui.Span{Text: text[match[0]:match[1]], Background: c.Theme().Accent.Alpha(0.24), PaddingX: 1, Radius: 2})
		start = match[1]
	}
	if start < len(text) {
		spans = append(spans, ui.Span{Text: text[start:]})
	}
	return ui.RichText(c, spans...)
}
