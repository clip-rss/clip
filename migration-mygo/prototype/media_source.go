package main

import "golang.org/x/net/html"

// HTML media can use src or source children. The prototype tries the first
// permitted address; codec negotiation remains a system-player experiment.
func readerMediaURL(n *html.Node, base string) string {
	key := "src"
	if n.Data == "object" {
		key = "data"
	}
	if target := resolveReaderURL(attr(n, key), base, true); target != "" {
		return target
	}
	if n.Data == "video" || n.Data == "audio" {
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			if ch.Type == html.ElementNode && ch.Data == "source" {
				if target := resolveReaderURL(attr(ch, "src"), base, true); target != "" {
					return target
				}
			}
		}
	}
	return ""
}
