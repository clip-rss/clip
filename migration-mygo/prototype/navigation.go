package main

import (
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// A fragment on another article is still an external link, not a local jump.
func readerLocalAnchor(target string, bases ...string) (string, bool) {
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

func (s *readerState) navigateAnchor(anchor string) {
	index, exists := s.anchorBlocks[anchor]
	if anchor == "" {
		index, exists = 0, len(s.blocks) > 0
	}
	if !exists {
		s.navigationStatus = "未找到正文锚点：" + anchor
		return
	}
	s.returnPositions = append(s.returnPositions, s.readerScroll.Y)
	s.pendingAnchor = index
	s.pendingCellAnchor = ""
	if anchor != "" && s.blocks[index].Table > 0 {
		walkReaderBlocks(s.blocks[index].Cells, func(b *readerBlock) {
			if b.Table == 0 && slices.Contains(b.Anchors, anchor) {
				s.pendingCellAnchor = anchor
			}
		})
	}
	s.navigationStatus = ""
}

func (s *readerState) returnFromAnchor() {
	if len(s.returnPositions) == 0 {
		return
	}
	last := len(s.returnPositions) - 1
	s.readerScroll.Y = s.returnPositions[last]
	s.returnPositions = s.returnPositions[:last]
	s.pendingAnchor = -1
	s.pendingCellAnchor = ""
	s.navigationStatus = ""
}

func (s *readerState) clearNavigation() {
	s.pendingAnchor = -1
	s.pendingCellAnchor = ""
	s.returnPositions = nil
	s.navigationStatus = ""
}
