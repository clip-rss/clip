package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/clip-rss/clip/internal/store"
)

const readerReviewTitle = "05 Reader · 正文结构与全文切换"
const readerReviewContent = `<p>这份内容来自 RSS 正文，而非文章列表摘要。</p><h2>保留文章的结构</h2><p>段落、<strong>粗体</strong>、<em>斜体</em>、<code>inline code</code> 和 <a href="../guide">外部链接</a>。</p><blockquote><p>统一阅读样式，保留正文内容。</p></blockquote><ol start="3"><li>保留列表编号</li><li>支持中文与 English 混排</li></ol><pre>func read() {
  return article
}</pre><table><tr><th>组件</th><th>状态</th></tr><tr><td>正文</td><td>原生阅读文档</td></tr></table>`
const readerReviewFull = `<p>这是独立存储的全文。使用顶部按钮切回 RSS 正文，再切回全文。</p>` + readerReviewContent

func addReaderFixture(directory string, anchor time.Time) error {
	db, err := store.OpenAt(filepath.Join(directory, "clip.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	feed := store.Feed{Title: "阶段05 · Reading", URL: "https://reader.invalid/rss", Status: "paused", UpdateInterval: 60, MaxItems: 100}
	if err := db.CreateFeed(&feed); err != nil {
		return err
	}
	for i, sample := range []struct{ title, content, full string }{
		{readerReviewTitle, readerReviewContent, readerReviewFull},
		{"05 Reader · 长文与锚点", `<p><a href="#middle">跳转到中部</a></p>` + strings.Repeat("<p>跳转前的正文段落。Long article before the anchor.</p>", 30) + `<h2 id="middle">中部锚点</h2>` + strings.Repeat("<p>跳转后的正文段落。Long article after the anchor.</p>", 30), ""},
		{"05 Reader · 嵌套表格", `<table><tr><th colspan="2">共享表格网格</th></tr><tr><td rowspan="2"><p>单元格段落</p><ul><li>嵌套列表</li></ul></td><td>A</td></tr><tr><td><table><tr><td>内层表格</td></tr></table></td></tr></table>`, ""},
		{"05 Reader · 无正文", "", ""},
	} {
		item := store.Item{FeedID: feed.ID, Title: sample.title, URL: "https://reader.invalid/articles/" + strconv.Itoa(i), Author: "Clip", PublishedAt: anchor.Add(time.Hour - time.Duration(i)*time.Minute), Categories: `["阅读","Native UI"]`, Content: sample.content, Summary: "仅供列表显示的摘要，不应替代正文。", Note: "合成笔记 / Synthetic note"}
		if err := db.CreateItem(&item); err != nil {
			return err
		}
		if sample.full != "" {
			if err := db.SaveFullContent(item.ID, sample.full); err != nil {
				return err
			}
		}
	}
	return os.WriteFile(filepath.Join(directory, "READER-FIXTURE.txt"), []byte("Phase05 reading samples: structured RSS and full content, long article/anchor, nested table, empty body. All feeds paused.\n"), 0644)
}
