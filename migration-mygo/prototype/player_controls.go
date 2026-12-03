package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

func (s *readerState) videoControls(c *ui.Context, index int) {
	p := s.blocks[index].Player
	s.playerControls(c, p)
}

func (s *readerState) playerControls(c *ui.Context, p *ui.VideoPlayer) {
	if err := p.Err(); err != nil {
		ui.Text(c, "视频解码失败："+err.Error()).Wrap()
	}
	position, duration := p.Position(), p.Duration()
	ui.Text(c, fmt.Sprintf("播放位置 %.1fs / %.1fs", position.Seconds(), duration.Seconds()))
	if duration > 0 {
		seconds := position.Seconds()
		ui.Slider(c, &seconds, 0, duration.Seconds()).Label("视频播放进度").FillWidth().OnChange(func() {
			p.Seek(time.Duration(seconds * float64(time.Second)))
		})
	}
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c, "暂停 / 继续").Clicked() {
			if p.Playing() {
				p.Pause()
			} else {
				p.Play()
			}
		}
		if ui.Button(c, "从头播放").Clicked() {
			p.Seek(0)
			p.Play()
		}
		if ui.Button(c, "停止并释放视频").Clicked() {
			s.closeMediaPlayers()
		}
	})
}
