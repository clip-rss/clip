package main

import (
	"fmt"
	"html"
	"net"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
)

func serveFixture(address string, anchor time.Time) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("review server requires a loopback IP address")
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	base := "http://" + listener.Addr().String()
	fmt.Printf("Review control: %s/\nAdd RSS: %s/rss\nError RSS: %s/error\nStop with Ctrl+C.\n", base, base, base)
	server := &http.Server{Handler: reviewHandler(base, anchor), ReadHeaderTimeout: 5 * time.Second}
	return server.Serve(listener)
}

func reviewHandler(base string, anchor time.Time) http.Handler {
	var revision atomic.Int32
	revision.Store(1)
	mux := http.NewServeMux()
	mux.HandleFunc("/reader/", readerMediaHandler)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><title>Clip 04A review</title><h1>本地审阅源 / Local review feed</h1><p>Revision: %d</p><p>添加地址 / Add: <a href="/rss">%s/rss</a></p><form method="post" action="/advance"><button>新增一篇 / Add one article</button></form><p>点击后回到Clip手动刷新；每次增加一篇，既有文章保持不变。</p><p><a href="/error">503 error endpoint</a></p>`, revision.Load(), html.EscapeString(base))
	})
	mux.HandleFunc("/advance", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		// Keep review data bounded even after accidental repeated clicks.
		for current := revision.Load(); current < 1000; current = revision.Load() {
			if revision.CompareAndSwap(current, current+1) {
				break
			}
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("/rss", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><title>04A 本地审阅 / Local review</title><link>%s/</link><description>Deterministic local review feed</description>`, html.EscapeString(base))
		for index := int(revision.Load()); index >= 1; index-- {
			fmt.Fprintf(w, `<item><guid isPermaLink="false">clip-review-%d</guid><title>04A searchable %d · 阅读与设计</title><link>%s/article/%d</link><pubDate>%s</pubDate><description><![CDATA[<p>本地合成正文 / Local synthetic reading content %d.</p>]]></description></item>`, index, index, html.EscapeString(base), index, anchor.Add(time.Duration(index-1)*time.Minute).Format(time.RFC1123Z), index)
		}
		fmt.Fprint(w, "</channel></rss>")
	})
	mux.HandleFunc("/article/", func(w http.ResponseWriter, r *http.Request) {
		index, err := strconv.Atoi(r.URL.Path[len("/article/"):])
		if err != nil || index < 1 || index > int(revision.Load()) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><title>04A searchable %d</title><article><h1>本地原文 / Local original %d</h1><p>用于核对浏览器打开目标；不包含真实用户内容。</p></article>`, index, index)
	})
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprint(w, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="6" fill="#2563eb"/><path d="M23 9H13a7 7 0 0 0 0 14h10" fill="none" stroke="white" stroke-width="4"/></svg>`)
	})
	mux.HandleFunc("/error", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "04A synthetic service unavailable", http.StatusServiceUnavailable)
	})
	return mux
}
