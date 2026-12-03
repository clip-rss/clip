package main

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestVariableHeightListReachesTargetAndEnd(t *testing.T) {
	p := &probe{}
	tt := ui.NewTester(p.view, 640, 600)
	if p.built <= 0 || p.built >= 10000 {
		t.Fatalf("built %d rows", p.built)
	}
	p.list.ScrollTo(4999, ui.Start)
	tt.Frame()
	if !tt.HasText("条目 5000") {
		t.Fatalf("target missing: %v", tt.Texts())
	}
	p.expanded = true
	tt.Frame()
	first, last := p.list.Visible()
	if first > 4999 || last <= 4999 {
		t.Fatalf("lost target after reflow: %d %d", first, last)
	}
	p.list.ScrollToEnd()
	tt.Frame()
	if !tt.HasText("条目 10000") {
		t.Fatalf("end missing: %v", tt.Texts())
	}
	if p.built >= 10000 {
		t.Fatal("list materialized every row")
	}
}
