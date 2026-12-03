package main

import (
	"context"
	"embed"
	"strings"
	"sync"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/video"
)

//go:embed samples/*.html
var readerSamples embed.FS

type readerState struct {
	sidebar, list                      float32
	selected, mode                     int
	query                              string
	names                              []string
	articles                           []readerInput
	source, sourceKind, articleURL     string
	blocks                             []readerBlock
	comparison                         string
	readerScroll                       ui.ScrollState
	anchorBlocks                       map[string]int
	pendingAnchor                      int
	pendingCellAnchor                  string
	cellAnchorHandles                  map[string]*ui.Handle
	cellBlockHandles                   map[*readerBlock]*ui.Handle
	returnPositions                    []float32
	navigationStatus                   string
	fontFamily                         string
	fontOptions                        []string
	fontStatus                         string
	fontSize, lineHeight, contentWidth float32
	blockHandles                       []ui.Handle
	viewport                           ui.Handle
	media                              *mediaBridge
	imageClient                        *fetcher.Client
	imagePending                       map[string]context.CancelFunc
	imageGeneration                    uint64
	imageMu                            sync.Mutex
	imageResults                       []imageProbeCompletion
	imageServices                      ui.Services
	markdownOpts                       *markdown.Options
	mediaStatus                        string
	searchHandle                       ui.Handle
	helpOpen                           bool
	helpWasOpen, helpReturnSearch      bool
}

type readerBlock struct {
	Kind, Text string
	Depth      int
	QuoteDepth int
	Prefix     string
	Spans      []ui.Span
	Cells      []readerBlock
	Blocks     []readerBlock
	ColSpan    int
	RowSpan    int
	Table      int
	RowGroup   int
	URL        string
	BaseURL    string
	Links      map[int]string
	Anchors    []string
	Player     *ui.VideoPlayer
	MediaLease string
	Image      ui.ImageSource
	ImageState string
	GIFPlayer  *ui.VideoPlayer
}

func newReaderState() *readerState {
	s := &readerState{sidebar: 220, list: 280, fontFamily: "Segoe UI", fontOptions: []string{"Segoe UI", "Microsoft YaHei", "SimSun"}, fontSize: 17, lineHeight: 1.6, contentWidth: 800}
	entries, err := readerSamples.ReadDir("samples")
	if err != nil {
		panic(err)
	}
	for _, entry := range entries {
		data, err := readerSamples.ReadFile("samples/" + entry.Name())
		if err != nil {
			panic(err)
		}
		s.names = append(s.names, entry.Name())
		s.articles = append(s.articles, readerInput{Content: string(data), ArticleURL: sampleBaseURL})
	}
	s.selectArticle(0)
	s.imageClient = fetcher.NewClient(fetcher.WithTimeout(30 * time.Second))
	s.imagePending = make(map[string]context.CancelFunc)
	return s
}

func (s *readerState) selectArticle(index int) {
	s.cancelImages()
	s.closeMediaPlayers()
	s.readerScroll.Y = 0
	s.pendingAnchor = -1
	s.pendingCellAnchor = ""
	s.cellAnchorHandles = make(map[string]*ui.Handle)
	s.cellBlockHandles = make(map[*readerBlock]*ui.Handle)
	s.returnPositions = nil
	s.navigationStatus = ""
	s.selected = index
	s.source, s.sourceKind = s.articles[index].source()
	s.articleURL = s.articles[index].baseURL()
	s.blocks = parseReader(s.source, s.articleURL)
	s.blockHandles = make([]ui.Handle, len(s.blocks))
	s.anchorBlocks = map[string]int{}
	for i, b := range s.blocks {
		for _, anchor := range b.Anchors {
			if _, exists := s.anchorBlocks[anchor]; !exists {
				s.anchorBlocks[anchor] = i
			}
		}
	}
	s.comparison = htmlMarkdown(s.source, s.articleURL)
}

func (s *readerState) view(c *ui.Context) {
	s.imageServices = c.Services()
	if h := s.cellAnchorHandles[s.pendingCellAnchor]; s.pendingCellAnchor != "" && h != nil {
		r := h.Bounds(c)
		if r.H > 0 {
			s.readerScroll.Y = max(0, s.readerScroll.Y+r.Y-s.viewport.Bounds(c).Y)
			s.pendingCellAnchor = ""
			s.pendingAnchor = -1
		}
	}
	s.applyImageResults(c)
	c.OnWindowShortcut(ui.Cmd, ui.KeyF, func() { s.searchHandle.Focus(c) })
	c.OnWindowShortcut(0, ui.KeyF6, func() {
		if s.mode == 0 {
			for i, block := range s.blocks {
				if block.Table == 0 && block.Text != "" {
					s.blockHandles[i].Focus(c)
					return
				}
			}
		}
		s.viewport.Focus(c)
	})
	c.OnWindowShortcut(ui.Alt, ui.KeyLeft, s.returnFromAnchor)
	c.OnWindowShortcut(0, ui.KeyF1, func() { s.openHelp(c) })
	ui.Split(c, &s.sidebar, func() {
		ui.Scroll(c).Fill().Children(func() {
			ui.Column(c).FillWidth().Shrink(0).Padding(12).Gap(12).Children(func() {
				ui.Text(c, "Clip · 阶段 01")
				ui.Text(c, "隔离样本，不读取用户数据库").Wrap()
				ui.TextArea(c, &s.query).Height(100).Bind(&s.searchHandle).Label("筛选样本")
				ui.Button(c, "原型操作帮助").OnClick(func() { s.openHelp(c) })
				ui.Text(c, "正文来源："+s.sourceKind).Wrap()
				ui.Text(c, "远程图片与视频仅在显式点击后加载").Wrap()
				if ui.Button(c, "切换 RSS / 全文").Disabled(strings.TrimSpace(s.articles[s.selected].FullContent) == "").Clicked() {
					s.articles[s.selected].UseFullContent = !s.articles[s.selected].UseFullContent
					s.selectArticle(s.selected)
				}
				if s.articleURL != "" {
					ui.Link(c, "打开文章原文", s.articleURL)
				}
				ui.Button(c, "返回跳转前位置").Disabled(len(s.returnPositions) == 0).OnClick(s.returnFromAnchor)
				if s.navigationStatus != "" {
					ui.Text(c, s.navigationStatus).Wrap()
				}
				if s.media != nil {
					ui.Text(c, s.media.requestSummary()).Wrap()
				}
				if s.mediaStatus != "" {
					ui.Text(c, s.mediaStatus).Wrap()
				}
				if ui.Button(c, "文档节点").Clicked() {
					s.closeMediaPlayers()
					s.cancelImages()
					s.mode = 0
					s.clearNavigation()
				}
				if ui.Button(c, "Markdown 候选").Clicked() {
					s.closeMediaPlayers()
					s.cancelImages()
					s.mode = 1
					s.clearNavigation()
				}
				if ui.Button(c, "HTML 源码").Clicked() {
					s.closeMediaPlayers()
					s.cancelImages()
					s.mode = 2
					s.clearNavigation()
				}
				if ui.Button(c, "Markdown 源码").Clicked() {
					s.closeMediaPlayers()
					s.cancelImages()
					s.mode = 3
					s.clearNavigation()
				}
				s.typographyControls(c)
			})
		})
	}, func() {
		ui.Split(c, &s.list, func() {
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).FillWidth().Padding(12).Gap(16).Children(func() {
					for i, name := range s.names {
						if s.query != "" && !strings.Contains(name, s.query) {
							continue
						}
						if ui.Button(c, name).Clicked() {
							s.selectArticle(i)
						}
					}
				})
			})
		}, func() {
			ui.Scroll(c).Fill().Focusable().Bind(&s.viewport).TrackScroll(&s.readerScroll).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(s.contentWidth).Shrink(0).Padding(24).Gap(12).Font(s.fontFamily).FontSize(s.fontSize).LineHeight(s.lineHeight).Selectable().Children(func() {
					switch s.mode {
					case 1:
						if ui.Button(c, "加载 Markdown 图片 / 重试").Clicked() {
							s.enableMarkdownImages()
						}
						markdown.View(c, s.comparison, s.markdownOpts)
					case 2:
						ui.Text(c, s.source).Wrap()
					case 3:
						ui.Text(c, s.comparison).Wrap()
					default:
						for i, b := range s.blocks {
							var element ui.Element
							size := readerBlockFontSize(b.Kind, s.fontSize)
							if b.Table > 0 {
								seen := false
								for j := 0; j < i; j++ {
									if s.blocks[j].Table == b.Table {
										seen = true
										break
									}
								}
								if seen {
									continue
								}
								s.tableView(c, b.Table)
								continue
							} else {
								element = renderReaderSpans(c, b, s.navigateAnchor).FontSize(size).PaddingStart(float32(b.Depth) * 16).Wrap()
							}
							element.Bind(&s.blockHandles[i])
							if s.pendingAnchor == i {
								element.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
								s.pendingAnchor = -1
							}
							if b.URL != "" {
								ui.Link(c, "打开资源 / 原文", b.URL)
							}
							if b.Kind == "img" {
								s.imageControls(c, i)
							}
							if b.Kind == "video" {
								if b.Player != nil {
									ui.Video(c, b.Player).Size(480, 270)
									s.videoControls(c, i)
								} else if b.URL != "" {
									if ui.Button(c, "播放文章视频").Clicked() {
										s.playVideo(i, b.URL, s.articleURL, false)
									}
									if ui.Button(c, "播放合成 H.264 测试片段").Clicked() {
										s.playSyntheticVideo(i)
									}
								}
							}
						}
					}
				})
			})
		}).Fill()
	}).Fill()
	wasOpen := s.helpOpen || s.helpWasOpen
	ui.AlertDialog(c, &s.helpOpen, "阶段 01 操作说明", "Ctrl/Cmd+F：聚焦样本筛选；F6：聚焦正文；Alt+左箭头：返回锚点跳转前位置；Tab/Shift+Tab：切换焦点；Escape：关闭本弹窗。视频仅在点击播放后联网。", "关闭")
	if wasOpen && !s.helpOpen {
		if s.helpReturnSearch {
			s.searchHandle.Focus(c)
		} else {
			s.viewport.Focus(c)
		}
	}
	s.helpWasOpen = s.helpOpen
}

func (s *readerState) openHelp(c *ui.Context) {
	s.helpReturnSearch = s.searchHandle.Focused(c)
	s.helpOpen = true
}

func (s *readerState) playSyntheticVideo(index int) {
	if s.media == nil {
		s.mediaStatus = "本机媒体转发器未启动"
		return
	}
	s.playVideo(index, s.media.fixtureURL, s.articleURL, true)
}

func (s *readerState) playVideo(index int, raw, articleURL string, synthetic bool) {
	if index < 0 || index >= len(s.blocks) || s.blocks[index].Kind != "video" {
		return
	}
	s.playVideoBlock(&s.blocks[index], raw, articleURL, synthetic)
}

func (s *readerState) playVideoBlock(b *readerBlock, raw, articleURL string, synthetic bool) {
	if s.media == nil {
		s.mediaStatus = "本机媒体转发器未启动"
		return
	}
	s.closeMediaPlayers()
	proxyURL, err := s.media.register(raw, articleURL)
	if err != nil {
		s.mediaStatus = "媒体地址校验失败：" + err.Error()
		return
	}
	player, err := video.OpenURL(proxyURL)
	if err != nil {
		s.media.revoke(proxyURL)
		s.mediaStatus = "系统播放器无法打开视频：" + err.Error()
		return
	}
	b.Player = player
	b.MediaLease = proxyURL
	s.mediaStatus = "已打开文章视频；播放与拖动结果需实机核对"
	if synthetic {
		s.mediaStatus = "正在通过 Clip 代理播放合成测试片段（不代表文章源站媒体通过）"
	}
}

func (s *readerState) closeMediaPlayers() {
	walkReaderBlocks(s.blocks, func(b *readerBlock) {
		// Cancel network work before waiting for the system decoder to close.
		if b.MediaLease != "" && s.media != nil {
			s.media.revoke(b.MediaLease)
			b.MediaLease = ""
		}
		if b.Player != nil {
			b.Player.Close()
			b.Player = nil
		}
	})
	s.mediaStatus = ""
}
