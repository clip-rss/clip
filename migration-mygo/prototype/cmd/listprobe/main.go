package main

import (
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type probe struct {
	list     ui.ListState
	expanded bool
	built    int
}

func (p *probe) view(c *ui.Context) {
	ui.Column(c).Fill().Padding(16).Gap(12).Children(func() {
		ui.Text(c, "10,000 条可变高度列表探针").FontSize(22)
		ui.Row(c).Gap(12).Children(func() {
			ui.Button(c, "跳到 5000").OnClick(func() { p.list.ScrollTo(4999, ui.Start) })
			ui.Button(c, "跳到末尾").OnClick(p.list.ScrollToEnd)
			ui.Button(c, "切换摘要长度").OnClick(func() { p.expanded = !p.expanded })
		})
		ui.Text(c, "缩放窗口宽度后检查换行、滚动和项目位置；正文不使用此虚拟列表。").Wrap()
		p.built = 0
		p.list.Key = func(i int) any { return i }
		ui.List(c, &p.list, 10000, func(i int) {
			p.built++
			ui.Column(c).FillWidth().Padding(8).Gap(4).Children(func() {
				ui.Text(c, fmt.Sprintf("条目 %d", i+1)).Bold()
				repeats := 1 + i%5
				if p.expanded {
					repeats *= 3
				}
				ui.Text(c, strings.Repeat("中英混排摘要 Variable height list。", repeats)).Wrap()
			})
		}).Fill()
	})
}

func main() {
	smoke := flag.Bool("smoke", false, "exit after initial native layout")
	flag.Parse()
	p := &probe{}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Clip phase 01 — variable height list", Width: 640, Height: 600, Content: ui.View(p.view)})
		if *smoke {
			time.AfterFunc(2*time.Second, func() { mygo.App.Quit() })
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
