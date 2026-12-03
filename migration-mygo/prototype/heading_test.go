package main

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestHeadingHierarchyIsVisible(t *testing.T) {
	blocks := parseReader(`<h1>HeadingOne</h1><h2>HeadingTwo</h2><h3>HeadingThree</h3><h4>HeadingFour</h4><h5>HeadingFive</h5><h6>HeadingSix</h6>`)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Children(func() {
			for _, b := range blocks {
				renderReaderSpans(c, b).FontSize(readerBlockFontSize(b.Kind, 20))
			}
		})
	}, 500, 500)
	previous := float32(1000)
	for _, b := range blocks {
		box, ok := tt.Find(b.Text)
		if !ok || box.H <= 0 || box.H >= previous {
			t.Fatalf("heading %s does not decrease: %+v previous=%v", b.Kind, box, previous)
		}
		previous = box.H
	}
	if readerBlockFontSize("html", 20) != 20 || readerBlockFontSize("p", 20) != 20 {
		t.Fatal("non-heading text scaled")
	}
}
