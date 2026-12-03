package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/clip-rss/clip/internal/store"
	"golang.org/x/image/font/gofont/goregular"
)

const readerMediaTitle = "05 Reader · 媒体与完整阅读流程"
const readerMediaContent = `<p>图片支持点击放大、缩放、拖动和另存。查看媒体后修改排版、切换专注并编辑笔记。</p><img src="/reader/image.svg" alt="05 Reader image"><p>动画图片</p><img src="/reader/animation.gif" alt="05 Reader animation"><h2>视频与音频</h2><video src="/reader/video.mp4"></video><audio src="/reader/audio.wav"></audio><h2>失败与不支持的嵌入</h2><img src="/reader/missing.png" alt="可重试的图片失败"><video src="/reader/broken.mp4"></video><iframe src="/reader/embed">请打开原文</iframe>`

func addReaderMediaFixture(directory, origin string, anchor time.Time) error {
	u, err := url.Parse(origin)
	if err != nil || u == nil || u.Scheme != "http" || u.User != nil || net.ParseIP(u.Hostname()) == nil || !net.ParseIP(u.Hostname()).IsLoopback() {
		return fmt.Errorf("reader review origin must be loopback HTTP")
	}
	base := u.Scheme + "://" + u.Host
	db, err := store.OpenAt(filepath.Join(directory, "clip.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	feed := store.Feed{Title: "05 Media Review", URL: base + "/rss", Status: "paused", UpdateInterval: 60, MaxItems: 100}
	if err := db.CreateFeed(&feed); err != nil {
		return err
	}
	item := store.Item{FeedID: feed.ID, Title: readerMediaTitle, URL: base + "/reader/article", Content: readerMediaContent, PublishedAt: anchor.Add(2 * time.Hour), Author: "Clip"}
	if err := db.CreateItem(&item); err != nil {
		return err
	}
	fontDir := filepath.Join(directory, "fonts", "review-go")
	if err := os.MkdirAll(fontDir, 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(fontDir, "Go-Regular.ttf"), goregular.TTF, 0644)
}

func readerMediaHandler(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/reader/article":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html lang="zh"><meta charset="utf-8"><title>`+readerMediaTitle+`</title><body><article><h1>`+readerMediaTitle+`</h1>`+readerMediaContent+strings.Repeat(`<p>这段原文内容仅在按需提取全文后出现。Full content extraction keeps RSS content unchanged and preserves reading preferences and notes across restart.</p>`, 15)+`</article></body></html>`)
	case "/reader/image.svg":
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprint(w, `<svg xmlns="http://www.w3.org/2000/svg" width="960" height="480" viewBox="0 0 960 480"><rect width="960" height="480" fill="#253452"/><circle cx="220" cy="200" r="160" fill="#f4b57b"/><path d="M0 420 320 140 640 420 900 40 960 120V480H0" fill="#558b8f"/><path d="M0 0V480M120 0V480M240 0V480M360 0V480M480 0V480M600 0V480M720 0V480M840 0V480" stroke="#fff" opacity=".2" stroke-width="2"/></svg>`)
	case "/reader/animation.gif":
		palette := color.Palette{color.RGBA{32, 50, 80, 255}, color.RGBA{240, 180, 120, 255}}
		var frames []*image.Paletted
		for i := 0; i < 8; i++ {
			f := image.NewPaletted(image.Rect(0, 0, 240, 120), palette)
			for y := 20; y < 100; y++ {
				for x := i * 24; x < i*24+48; x++ {
					f.SetColorIndex(x, y, 1)
				}
			}
			frames = append(frames, f)
		}
		var data bytes.Buffer
		_ = gif.EncodeAll(&data, &gif.GIF{Image: frames, Delay: []int{10, 10, 10, 10, 10, 10, 10, 10}})
		w.Header().Set("Content-Type", "image/gif")
		http.ServeContent(w, r, "animation.gif", time.Time{}, bytes.NewReader(data.Bytes()))
	case "/reader/video.mp4":
		// Run the review helper from the repository root, as its scripts do.
		http.ServeFile(w, r, "migration-mygo/prototype/samples/native-player-test.mp4")
	case "/reader/audio.wav":
		var data bytes.Buffer
		data.WriteString("RIFF")
		_ = binary.Write(&data, binary.LittleEndian, uint32(36+16000*2))
		data.WriteString("WAVEfmt ")
		for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
			_ = binary.Write(&data, binary.LittleEndian, v)
		}
		data.WriteString("data")
		_ = binary.Write(&data, binary.LittleEndian, uint32(16000*2))
		for i := 0; i < 16000; i++ {
			_ = binary.Write(&data, binary.LittleEndian, int16(800*math.Sin(float64(i)*2*math.Pi*440/8000)))
		}
		w.Header().Set("Content-Type", "audio/wav")
		http.ServeContent(w, r, "audio.wav", time.Time{}, bytes.NewReader(data.Bytes()))
	case "/reader/broken.mp4":
		w.Header().Set("Content-Type", "video/mp4")
		fmt.Fprint(w, "invalid video codec fixture")
	default:
		http.NotFound(w, r)
	}
}
