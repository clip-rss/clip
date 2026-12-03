package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestReaderF6EnablesFullTextCopyWithoutMouse(t *testing.T) {
	s := newReaderState()
	s.selectArticle(2)
	tt := ui.NewTester(s.view, 1200, 800)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Key(0, ui.KeyF6)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if copied := tt.Clipboard(); !strings.Contains(copied, "第 1 段") || !strings.Contains(copied, "第 200 段") {
		t.Fatalf("F6 copy missing document: %q", copied)
	}
}

func TestReaderSearchCompositionCommitAndTabExit(t *testing.T) {
	s := newReaderState()
	tt := ui.NewTester(s.view, 1200, 800)
	tt.Key(ui.Cmd, ui.KeyF)
	if caret, ok := tt.TextCaret(); !ok || caret.H <= 0 {
		t.Fatalf("search has no IME caret: %+v %t", caret, ok)
	}
	tt.Compose("中文", 2)
	if s.query != "" {
		t.Fatalf("uncommitted composition changed search: %q", s.query)
	}
	tt.Type("中文")
	if s.query != "中文" {
		t.Fatalf("composition commit duplicated or lost text: %q", s.query)
	}
	tt.Key(0, ui.KeyTab)
	tt.Type("unexpected")
	if s.query != "中文" {
		t.Fatalf("Tab left search editable: %q", s.query)
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Compose("繁體", 2)
	tt.Type("繁體")
	if s.query != "繁體" {
		t.Fatalf("replacement commit: %q", s.query)
	}
}

func TestReaderSearchShortcutFocusAndModalRestore(t *testing.T) {
	s := newReaderState()
	tt := ui.NewTester(s.view, 1200, 800)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("long")
	if s.query != "long" || !tt.HasText("03-long.html") || tt.HasText("01-structure.html") {
		t.Fatalf("search shortcut/focus failed: query=%q texts=%v", s.query, tt.Texts())
	}
	tt.Key(0, ui.KeyF1)
	if !s.helpOpen || !tt.HasText("阶段 01 操作说明") || !tt.Focused("关闭") {
		t.Fatal("help dialog did not receive focus")
	}
	tt.Key(0, ui.KeyEscape)
	if s.helpOpen {
		t.Fatal("Escape did not close dialog")
	}
	tt.Type(".html")
	if s.query != "long.html" {
		t.Fatalf("dialog did not restore search focus: %q", s.query)
	}
	tt.Key(0, ui.KeyF6)
	tt.Type("should not edit search")
	if s.query != "long.html" {
		t.Fatal("F6 did not leave input focus")
	}
}

func TestReaderKeyboardAnchorReturnAndDialogBlocksShortcut(t *testing.T) {
	s := newReaderState()
	s.selectArticle(3)
	tt := ui.NewTester(s.view, 1200, 800)
	if err := tt.Click("跳转到中部"); err != nil {
		t.Fatal(err)
	}
	if len(s.returnPositions) != 1 || s.readerScroll.Y <= 0 {
		t.Fatal("anchor did not jump")
	}
	tt.Key(0, ui.KeyF1)
	tt.Key(ui.Alt, ui.KeyLeft)
	if len(s.returnPositions) != 1 {
		t.Fatal("background shortcut escaped modal")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(ui.Alt, ui.KeyLeft)
	if len(s.returnPositions) != 0 || s.readerScroll.Y != 0 {
		t.Fatal("keyboard return failed")
	}
}
