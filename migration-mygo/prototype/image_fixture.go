package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"net/http"
	"strings"
	"time"
)

// Synthetic, public fixtures served only by the isolated loopback probe.
func probeImageFixtures() (map[string][]byte, error) {
	palette := color.Palette{color.RGBA{35, 115, 190, 255}, color.RGBA{245, 185, 45, 255}}
	frames := []*image.Paletted{
		image.NewPaletted(image.Rect(0, 0, 240, 140), palette),
		image.NewPaletted(image.Rect(0, 0, 240, 140), palette),
	}
	for y := 0; y < 140; y++ {
		for x := 0; x < 240; x++ {
			index := uint8((x / 40) % 2)
			frames[0].SetColorIndex(x, y, index)
			frames[1].SetColorIndex(x, y, 1-index)
		}
	}
	var pngData, gifData bytes.Buffer
	if err := png.Encode(&pngData, frames[0]); err != nil {
		return nil, err
	}
	if err := gif.EncodeAll(&gifData, &gif.GIF{Image: frames, Delay: []int{50, 50}, LoopCount: 0}); err != nil {
		return nil, err
	}
	return map[string][]byte{
		"/image.png":    pngData.Bytes(),
		"/animated.gif": gifData.Bytes(),
		"/image.svg":    []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="240" height="140"><rect width="240" height="140" fill="#2373be"/><circle cx="120" cy="70" r="45" fill="#f5b92d"/></svg>`),
	}, nil
}

func serveProbeImage(w http.ResponseWriter, r *http.Request, fixtures map[string][]byte) bool {
	if r.URL.Path == "/broken.png" {
		http.Error(w, "synthetic missing image", http.StatusNotFound)
		return true
	}
	data, ok := fixtures[r.URL.Path]
	if !ok {
		return false
	}
	mime := "image/png"
	if strings.HasSuffix(r.URL.Path, ".gif") {
		mime = "image/gif"
	} else if strings.HasSuffix(r.URL.Path, ".svg") {
		mime = "image/svg+xml"
	}
	w.Header().Set("Content-Type", mime)
	http.ServeContent(w, r, r.URL.Path, time.Unix(0, 0), bytes.NewReader(data))
	return true
}

func (s *readerState) addLocalImageSample(base string) {
	s.names = append(s.names, "05-local-images.html")
	s.articles = append(s.articles, readerInput{ArticleURL: base + "/article", Content: fmt.Sprintf(`<h1>本机图片与动画 GIF</h1>
<p>无需外网。逐个点击 Load image / GIF：PNG 应显示蓝黄条纹，SVG 应显示蓝底黄圆，GIF 条纹每半秒交换颜色。停止后可重新加载；切篇或切换模式应停止播放。</p>
<h2>PNG 位图</h2><img src="%s/image.png" alt="蓝黄条纹 PNG">
<h2>SVG 矢量图</h2><img src="%s/image.svg" alt="蓝底黄圆 SVG">
<h2>动画 GIF</h2><img src="%s/animated.gif" alt="交替蓝黄条纹 GIF">
<h2>失败反馈</h2><img src="%s/broken.png" alt="预期 HTTP 404">
<p>Markdown 候选需点击“加载 Markdown 图片 / 重试”；动画请在文档节点模式查看。</p>`, base, base, base, base)})
}
