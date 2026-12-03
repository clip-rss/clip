// This isolated module checks the migration toolchain without changing Clip's module.
package main

import (
	"flag"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	smoke := flag.Bool("smoke", false, "exit after building the first native view")
	reader := flag.Bool("reader", false, "open the phase 01 isolated reading prototype")
	fontsDir := flag.String("fonts-dir", "", "explicit isolated directory of TTF/OTF/TTC fonts for the reading probe")
	articleJSON := flag.String("article-json", "", "explicit read-only JSON article snapshot (content, full_content, article_url, use_full_content)")
	readerMode := flag.Int("reader-mode", 0, "initial candidate: 0 document, 1 Markdown, 2 HTML source, 3 Markdown source")
	flag.Parse()
	if *readerMode < 0 || *readerMode > 3 || (*readerMode != 0 && !*reader) {
		log.Fatal("-reader-mode must be 0..3 and requires -reader")
	}
	var article readerInput
	if *articleJSON != "" {
		if !*reader {
			log.Fatal("-article-json requires -reader")
		}
		var err error
		article, err = loadReaderInput(*articleJSON)
		if err != nil {
			log.Fatalf("load article snapshot: %v", err)
		}
	}
	var first sync.Once
	var rendered atomic.Bool
	if *smoke {
		time.AfterFunc(15*time.Second, func() { mygo.App.Quit() })
	}
	mygo.App.WhenReady(func() {
		log.Print("application ready")
		if *reader {
			state := newReaderState()
			mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
				state.cancelImages()
				state.closeMediaPlayers()
			})
			if *articleJSON != "" {
				state.names = append(state.names, "导入文章（只读）")
				state.articles = append(state.articles, article)
				state.selectArticle(len(state.articles) - 1)
			}
			bridge, err := newMediaBridge()
			if err != nil {
				log.Printf("native media relay unavailable: %v", err)
			} else {
				state.media = bridge
				state.addLocalImageSample(bridge.fixture.URL)
				state.names = append(state.names, "10-table-media.html")
				state.articles = append(state.articles, readerInput{ArticleURL: bridge.fixture.URL + "/article", Content: fmt.Sprintf(`<h1>表格内媒体</h1><p>合成离线样本，点击后加载，停止/切篇应释放。图片/GIF/视频各在独立单元格。</p><table><tr><th>图片</th><th>动画</th></tr><tr><td><img src="%s/image.png"></td><td><table><tr><td><img src="%s/animated.gif"></td></tr></table></td></tr><tr><td colspan="2"><video src="%s"></video></td></tr></table>`, bridge.fixture.URL, bridge.fixture.URL, bridge.fixtureURL)})
				mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
					bridge.close()
				})
				log.Printf("native media relay listening on %s", bridge.listener.Addr())
			}
			if *fontsDir != "" {
				families, err := registerReaderFonts(*fontsDir)
				state.fontOptions = append(state.fontOptions, families...)
				state.fontStatus = "已注册字体族：" + fmt.Sprint(len(families))
				if err != nil {
					state.fontStatus += "；部分加载失败：" + err.Error()
				}
				log.Print(state.fontStatus)
			}
			state.mode = *readerMode
			mygo.NewWindow(mygo.WindowOptions{
				Title: "Clip phase 01 — native reader prototype",
				Width: 1200, Height: 800,
				Content: ui.View(func(c *ui.Context) {
					first.Do(func() {
						rendered.Store(true)
						log.Print("native reader view built")
						if *smoke {
							time.AfterFunc(2*time.Second, func() { mygo.App.Quit() })
						}
					})
					state.view(c)
				}),
			})
			return
		}
		mygo.NewWindow(mygo.WindowOptions{
			Title: "Clip phase 00 compatibility probe",
			Width: 640, Height: 400,
			Content: ui.View(func(c *ui.Context) {
				first.Do(func() {
					rendered.Store(true)
					log.Print("native view built")
					if *smoke {
						time.AfterFunc(2*time.Second, func() { mygo.App.Quit() })
					}
				})
				ui.Column(c).Fill().Center().Children(func() {
					ui.Text(c, "Clip / mygo v0.9.2 / Go 1.27.3")
				})
			}),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	if *smoke && !rendered.Load() {
		log.Fatal("native view was not built before shutdown")
	}
}
