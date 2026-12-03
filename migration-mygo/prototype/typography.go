package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Read only an explicitly supplied directory, never the real Clip profile.
func registerReaderFonts(dir string) ([]string, error) {
	var families []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".ttf" && ext != ".otf" && ext != ".ttc" && ext != ".otc" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		family := "Clip Probe " + filepath.Base(filepath.Dir(path))
		if err := ui.RegisterFont(data, family); err != nil {
			return fmt.Errorf("register %s: %w", filepath.Base(path), err)
		}
		if !slices.Contains(families, family) {
			families = append(families, family)
		}
		return nil
	})
	return families, err
}

func (s *readerState) preserveTypographyPosition(c *ui.Context) {
	// Reflow keeps the first visible document block, rather than an obsolete
	// pixel offset or a fraction of the article's new height.
	if s.mode == 0 && s.readerScroll.Y > 0 {
		viewport := s.viewport.Bounds(c)
		for i, handle := range s.blockHandles {
			r := handle.Bounds(c)
			if r.H > 0 && r.Y+r.H > viewport.Y {
				s.pendingAnchor = i
				break
			}
		}
	}
	s.returnPositions = nil // Old offsets refer to the previous layout.
}

func (s *readerState) typographyControls(c *ui.Context) {
	ui.Text(c, "阅读样式（文档节点）")
	ui.Select(c, &s.fontFamily, s.fontOptions).OnChange(func() { s.preserveTypographyPosition(c) })
	if s.fontStatus != "" {
		ui.Text(c, s.fontStatus).Wrap()
	}
	ui.Text(c, fmt.Sprintf("字号 %.0f · 行高 %.1f · 宽度 %.0f", s.fontSize, s.lineHeight, s.contentWidth)).Wrap()
	ui.Button(c, "增大字号").OnClick(func() { s.preserveTypographyPosition(c); s.fontSize = min(30, s.fontSize+2) })
	ui.Button(c, "减小字号").OnClick(func() { s.preserveTypographyPosition(c); s.fontSize = max(12, s.fontSize-2) })
	ui.Button(c, "切换行高").OnClick(func() {
		s.preserveTypographyPosition(c)
		if s.lineHeight < 1.9 {
			s.lineHeight = 2
		} else {
			s.lineHeight = 1.6
		}
	})
	ui.Button(c, "切换正文宽度").OnClick(func() {
		s.preserveTypographyPosition(c)
		if s.contentWidth > 500 {
			s.contentWidth = 460
		} else {
			s.contentWidth = 800
		}
	})
}
