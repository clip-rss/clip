package reading

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// A fragment on another article is still an external link, not a local jump.
func LocalAnchor(target string, bases ...string) (string, bool) {
	u, err := url.Parse(target)
	if err != nil || !strings.Contains(target, "#") {
		return "", false
	}
	fragment := u.Fragment
	u.Fragment, u.RawFragment = "", ""
	return fragment, u.String() == baseArgument(bases)
}

func nodeAnchors(n *html.Node) []string {
	if n.Type != html.ElementNode {
		return nil
	}
	var anchors []string
	if id := attr(n, "id"); id != "" {
		anchors = append(anchors, id)
	}
	if n.Data == "a" {
		if name := attr(n, "name"); name != "" {
			anchors = append(anchors, name)
		}
	}
	return anchors
}

func descendantAnchors(n *html.Node) []string {
	if ignored(n) {
		return nil
	}
	anchors := nodeAnchors(n)
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		anchors = append(anchors, descendantAnchors(ch)...)
	}
	return anchors
}
