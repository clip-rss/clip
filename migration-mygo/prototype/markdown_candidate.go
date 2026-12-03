package main

import (
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// This candidate walks the original HTML DOM independently of readerBlock.
// It is an experiment, not a selected production conversion library.
func htmlMarkdown(source string, bases ...string) string {
	base := baseArgument(bases)
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return "转换失败：" + err.Error()
	}
	var convert func(*html.Node) string
	children := func(n *html.Node) string {
		var out strings.Builder
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			out.WriteString(convert(ch))
		}
		return out.String()
	}
	convert = func(n *html.Node) string {
		if ignored(n) {
			return ""
		}
		if n.Type == html.TextNode {
			return escapeMarkdown(normalizeHTMLSpace(n.Data))
		}
		if n.Type != html.ElementNode {
			return children(n)
		}
		switch n.Data {
		case "pre":
			text := rawHTMLText(n)
			fence := strings.Repeat("`", max(3, longestRun(text, '`')+1))
			return "\n\n" + fence + "\n" + text + "\n" + fence + "\n\n"
		case "code":
			text := rawHTMLText(n)
			fence := strings.Repeat("`", max(1, longestRun(text, '`')+1))
			return fence + " " + text + " " + fence
		case "br":
			return "  \n"
		case "hr":
			return "\n\n---\n\n"
		case "strong", "b":
			return "**" + children(n) + "**"
		case "em", "i":
			return "*" + children(n) + "*"
		case "a":
			label := children(n)
			if target := resolveReaderURL(attr(n, "href"), base, false); target != "" {
				return "[" + label + "](<" + markdownDestination(target) + ">)"
			}
			return label
		case "h1", "h2", "h3", "h4", "h5", "h6":
			return "\n\n" + strings.Repeat("#", int(n.Data[1]-'0')) + " " + strings.TrimSpace(children(n)) + "\n\n"
		case "blockquote":
			return "\n\n> " + strings.ReplaceAll(strings.TrimSpace(children(n)), "\n", "\n> ") + "\n\n"
		case "ul", "ol":
			var out strings.Builder
			count := 1
			if value, err := strconv.Atoi(attr(n, "start")); err == nil {
				count = value
			}
			for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
				if ch.Type != html.ElementNode || ch.Data != "li" {
					if strings.TrimSpace(rawHTMLText(ch)) != "" {
						out.WriteString(convert(ch))
					}
					continue
				}
				prefix := "- "
				if n.Data == "ol" {
					prefix = fmt.Sprintf("%d. ", count)
					count++
				}
				body := strings.TrimSpace(children(ch))
				out.WriteString(prefix + strings.ReplaceAll(body, "\n", "\n"+strings.Repeat(" ", len(prefix))) + "\n")
			}
			return "\n\n" + out.String() + "\n"
		case "table":
			var rows [][]string
			var collect func(*html.Node)
			collect = func(row *html.Node) {
				if row != n && row.Type == html.ElementNode && row.Data == "table" {
					return
				}
				if row.Type == html.ElementNode && row.Data == "tr" {
					var cells []string
					for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
						if cell.Type == html.ElementNode && (cell.Data == "td" || cell.Data == "th") {
							cells = append(cells, strings.ReplaceAll(strings.TrimSpace(children(cell)), "\n", " "))
						}
					}
					rows = append(rows, cells)
					return
				}
				for ch := row.FirstChild; ch != nil; ch = ch.NextSibling {
					collect(ch)
				}
			}
			collect(n)
			width := 0
			for _, row := range rows {
				width = max(width, len(row))
			}
			if width == 0 {
				return children(n)
			}
			var out strings.Builder
			out.WriteString("\n\n")
			for i, row := range rows {
				for len(row) < width {
					row = append(row, "")
				}
				out.WriteString("| " + strings.Join(row, " | ") + " |\n")
				if i == 0 {
					out.WriteString("|" + strings.Repeat(" --- |", width) + "\n")
				}
			}
			return out.String() + "\n"
		}
		if mediaTag(n.Data) {
			label := escapeMarkdown("[待验证媒体/嵌入: " + n.Data + "] " + attr(n, "alt"))
			if target := readerMediaURL(n, base); target != "" {
				label = "[" + label + "](<" + markdownDestination(target) + ">)"
			}
			return "\n\n" + label + "\n\n" + children(n)
		}
		body := children(n)
		if blockTag(n.Data) {
			return "\n\n" + body + "\n\n"
		}
		return body
	}
	return strings.TrimSpace(convert(doc))
}

func escapeMarkdown(s string) string {
	return strings.NewReplacer("\\", "\\\\", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "`", "\\`", "|", "\\|", "#", "\\#", ">", "\\>", "!", "\\!", "~", "\\~", "-", "\\-", "+", "\\+", ".", "\\.").Replace(s)
}

func markdownDestination(s string) string {
	return strings.NewReplacer("<", "%3C", ">", "%3E", " ", "%20", "\n", "%0A", "\r", "%0D").Replace(s)
}

func normalizeHTMLSpace(s string) string {
	if s == "" {
		return ""
	}
	// Preserve separation between adjacent inline nodes without carrying HTML
	// indentation into Markdown (where it could accidentally become code).
	if strings.TrimSpace(s) == "" {
		return " "
	}
	text := strings.Join(strings.Fields(s), " ")
	if strings.TrimLeft(s, " \n\r\t") != s {
		text = " " + text
	}
	if strings.TrimRight(s, " \n\r\t") != s {
		text += " "
	}
	return text
}

func rawHTMLText(n *html.Node) string {
	if ignored(n) {
		return ""
	}
	if n.Type == html.TextNode {
		return n.Data
	}
	if n.Data == "br" {
		return "\n"
	}
	var out strings.Builder
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		out.WriteString(rawHTMLText(ch))
	}
	return out.String()
}

func longestRun(s string, target rune) int {
	best, run := 0, 0
	for _, r := range s {
		if r == target {
			run++
			best = max(best, run)
		} else {
			run = 0
		}
	}
	return best
}
