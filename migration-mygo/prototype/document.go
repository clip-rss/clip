package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"golang.org/x/net/html"
)

const sampleBaseURL = "https://example.com/feed/article"

// Only explicit web links and mail links can leave the native reader. Resources
// use HTTP(S) only; HTML base elements never override the article's base URL.
func resolveReaderURL(raw, base string, resource bool) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || strings.TrimSpace(raw) == "" {
		return ""
	}
	b, err := url.Parse(base)
	if err != nil {
		return ""
	}
	if !u.IsAbs() && (b.Hostname() == "" || b.User != nil || (b.Scheme != "http" && b.Scheme != "https")) {
		return ""
	}
	u = b.ResolveReference(u)
	if u.User != nil {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Hostname() == "" {
			return ""
		}
		resolved := u.String()
		if strings.HasSuffix(strings.TrimSpace(raw), "#") {
			resolved += "#"
		}
		return resolved
	case "mailto":
		if !resource {
			return u.String()
		}
	}
	return ""
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func ignored(n *html.Node) bool {
	return n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "head" || n.Data == "template")
}

func mediaTag(tag string) bool {
	return tag == "img" || tag == "video" || tag == "audio" || tag == "iframe" || tag == "object" || tag == "embed"
}

func blockTag(tag string) bool {
	switch tag {
	case "html", "body", "p", "div", "section", "article", "blockquote", "ul", "ol", "li", "table", "pre", "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	}
	return false
}

func parseReader(source string, bases ...string) []readerBlock {
	base := baseArgument(bases)
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return []readerBlock{{Kind: "error", Text: err.Error()}}
	}
	return parseReaderNode(doc, base)
}

func parseReaderNode(doc *html.Node, base string) []readerBlock {
	var blocks []readerBlock
	tables := map[*html.Node]int{}
	groups := map[*html.Node]int{}
	var walk func(*html.Node, int, string, string)
	walk = func(n *html.Node, depth int, kind, prefix string) {
		if ignored(n) {
			return
		}
		first := len(blocks)
		if anchors := nodeAnchors(n); len(anchors) > 0 {
			defer func() {
				if len(blocks) == first {
					blocks = append(blocks, readerBlock{Kind: "anchor", Depth: depth})
				}
				blocks[first].Anchors = append(blocks[first].Anchors, anchors...)
			}()
		}
		if n.Type == html.ElementNode {
			if mediaTag(n.Data) {
				label := "[待验证媒体/嵌入: " + n.Data + "]"
				if alt := attr(n, "alt"); alt != "" {
					label += " " + alt
				}
				blocks = append(blocks, readerBlock{Kind: n.Data, Text: label, Depth: depth, URL: readerMediaURL(n, base), BaseURL: base})
				for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
					walk(ch, depth, "text", "")
				}
				return
			}
			switch n.Data {
			case "ul", "ol":
				count := 1
				step := 1
				for _, a := range n.Attr {
					if n.Data == "ol" && a.Key == "reversed" {
						step = -1
						count = 0
						for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
							if ch.Type == html.ElementNode && ch.Data == "li" {
								count++
							}
						}
					}
				}
				if start, err := strconv.Atoi(attr(n, "start")); err == nil {
					count = start
				}
				for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
					if n.Data == "ol" && ch.Type == html.ElementNode && ch.Data == "li" {
						if value, err := strconv.Atoi(attr(ch, "value")); err == nil {
							count = value
						}
					}
					mark := "• "
					if n.Data == "ol" {
						mark = fmt.Sprintf("%d. ", count)
					}
					if ch.Type == html.ElementNode && ch.Data == "li" {
						walk(ch, depth+1, "li", mark)
						count += step
					} else {
						walk(ch, depth, "text", "")
					}
				}
				return
			case "blockquote":
				depth++
				prefix += "│ "
				defer func() {
					for i := first; i < len(blocks); i++ {
						blocks[i].QuoteDepth++
					}
				}()
			case "tr":
				row := readerBlock{Kind: "tr", Depth: depth}
				if groups[n.Parent] == 0 {
					groups[n.Parent] = len(groups) + 1
				}
				row.RowGroup = groups[n.Parent]
				for p := n.Parent; p != nil; p = p.Parent {
					if p.Type == html.ElementNode && p.Data == "table" {
						if tables[p] == 0 {
							tables[p] = len(tables) + 1
						}
						row.Table = tables[p]
						break
					}
				}
				for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
					if ch.Type == html.ElementNode && (ch.Data == "td" || ch.Data == "th") {
						if ch.Data == "th" {
							row.Kind = "thead-row"
						}
						cell := readerBlock{Kind: ch.Data, BaseURL: base}
						cell.ColSpan = htmlSpan(attr(ch, "colspan"))
						cell.RowSpan = htmlSpan(attr(ch, "rowspan"))
						if strings.TrimSpace(attr(ch, "rowspan")) == "0" {
							cell.RowSpan = 0
						}
						cell.Blocks = parseReaderNode(ch, base)
						cell.Spans = inlineSpans(ch, ui.Span{}, false, base)
						cell.Links = inlineTargets(ch, base)
						row.Anchors = append(row.Anchors, descendantAnchors(ch)...)
						for _, span := range cell.Spans {
							cell.Text += span.Text
						}
						row.Cells = append(row.Cells, cell)
						row.Text += cell.Text + "\t"
					}
				}
				blocks = append(blocks, row)
				return
			case "h1", "h2", "h3", "h4", "h5", "h6", "p", "pre":
				kind = n.Data
			}
		}
		var pending []ui.Span
		links := map[int]string{}
		var anchors []string
		flush := func() {
			var text strings.Builder
			for _, span := range pending {
				text.WriteString(span.Text)
			}
			if strings.TrimSpace(text.String()) != "" || len(anchors) > 0 {
				blocks = append(blocks, readerBlock{Kind: kind, BaseURL: base, Text: text.String(), Depth: depth, Prefix: prefix, Spans: pending, Links: links, Anchors: anchors})
				prefix = ""
			}
			pending = nil
			links = map[int]string{}
			anchors = nil
		}
		if n.Type == html.TextNode {
			pending = inlineSpans(n, ui.Span{}, kind == "pre", base)
			flush()
			return
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			if ch.Type == html.ElementNode && (blockTag(ch.Data) || mediaTag(ch.Data) || ch.Data == "tr" || ch.Data == "tbody" || ch.Data == "thead" || ch.Data == "tfoot") {
				flush()
				before := len(blocks)
				walk(ch, depth, kind, prefix)
				if len(blocks) > before {
					prefix = ""
				}
			} else {
				// Inline wrappers may contain media; split at their exact position.
				if containsMedia(ch) {
					flush()
					walk(ch, depth, kind, prefix)
					prefix = ""
				} else {
					anchors = append(anchors, descendantAnchors(ch)...)
					for i, target := range inlineTargets(ch, base) {
						links[len(pending)+i] = target
					}
					pending = append(pending, inlineSpans(ch, ui.Span{}, kind == "pre", base)...)
				}
			}
		}
		flush()
	}
	walk(doc, 0, "text", "")
	return blocks
}

func htmlSpan(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

func inlineTargets(n *html.Node, bases ...string) map[int]string {
	base := baseArgument(bases)
	targets := map[int]string{}
	index := 0
	var visit func(*html.Node, string)
	visit = func(n *html.Node, target string) {
		if ignored(n) {
			return
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			target = resolveReaderURL(attr(n, "href"), base, false)
		}
		if n.Type == html.ElementNode && mediaTag(n.Data) {
			index++
		}
		if n.Type == html.TextNode || n.Data == "br" {
			if target != "" {
				targets[index] = target
			}
			index++
			return
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			visit(ch, target)
		}
		if inlineBlockBreak(n) {
			index++
		}
	}
	visit(n, "")
	return targets
}

func renderReaderSpans(c *ui.Context, b readerBlock, onAnchor ...func(string)) ui.Element {
	return ui.RichText(c).Children(func() {
		if b.QuoteDepth > 0 {
			ui.Text(c, strings.Repeat("│ ", b.QuoteDepth))
			b.Prefix = strings.TrimLeft(b.Prefix, "│ ")
		}
		if b.Prefix != "" {
			ui.Text(c, b.Prefix)
		}
		if len(b.Spans) == 0 {
			ui.Text(c, b.Text)
		}
		for i, span := range b.Spans {
			if target := b.Links[i]; target != "" {
				anchor, local := readerLocalAnchor(target, b.BaseURL)
				if !local || len(onAnchor) > 0 {
					destination := target
					if local {
						destination = ""
					}
					link := ui.Link(c, span.Text, destination)
					if local {
						link.OnClick(func() { onAnchor[0](anchor) })
					}
					if span.Weight >= 700 {
						link.Bold()
					}
					if span.Italic {
						link.Italic()
					}
					continue
				}
			}
			ui.RichText(c, span)
		}
	})
}

func containsMedia(n *html.Node) bool {
	if n.Type == html.ElementNode && mediaTag(n.Data) {
		return true
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if containsMedia(ch) {
			return true
		}
	}
	return false
}

func inlineSpans(n *html.Node, style ui.Span, pre bool, bases ...string) []ui.Span {
	base := baseArgument(bases)
	if ignored(n) {
		return nil
	}
	if n.Type == html.TextNode {
		style.Text = n.Data
		if !pre {
			style.Text = strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(style.Text)
		}
		return []ui.Span{style}
	}
	if n.Type == html.ElementNode && mediaTag(n.Data) {
		style.Text = "[待验证媒体/嵌入: " + n.Data + "] " + attr(n, "alt")
		spans := []ui.Span{style}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			spans = append(spans, inlineSpans(ch, style, pre, base)...)
		}
		return spans
	}
	switch n.Data {
	case "strong", "b", "th":
		style.Weight = 700
	case "em", "i":
		style.Italic = true
	case "code", "pre":
		style.Font = "Consolas"
	case "br":
		style.Text = "\n"
		return []ui.Span{style}
	case "a":
		style.Underline = resolveReaderURL(attr(n, "href"), base, false) != ""
	}
	var spans []ui.Span
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		spans = append(spans, inlineSpans(ch, style, pre, base)...)
	}
	if inlineBlockBreak(n) {
		spans = append(spans, ui.Span{Text: "\n"})
	}
	return spans
}

// Table cells can contain block content. Keep its text and line boundaries;
// the link walker counts the same separator spans so targets stay aligned.
func inlineBlockBreak(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	switch n.Data {
	case "p", "div", "li", "tr", "blockquote", "pre", "table":
		return true
	}
	return false
}
