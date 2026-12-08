package main

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// Match retained ArticleRow's DOMParser body.textContent and JS whitespace fold.
// This only changes display text; the stored feed summary stays intact.
func articleSummaryText(source string) string {
	if source == "" {
		return ""
	}
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return ""
	}
	var text strings.Builder
	var collect func(*html.Node, bool)
	collect = func(node *html.Node, inBody bool) {
		inBody = inBody || node.Type == html.ElementNode && node.Data == "body"
		if inBody && node.Type == html.TextNode {
			text.WriteString(node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			collect(child, inBody)
		}
	}
	collect(doc, false)
	return strings.Join(strings.FieldsFunc(text.String(), func(r rune) bool {
		return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r)
	}), " ")
}
