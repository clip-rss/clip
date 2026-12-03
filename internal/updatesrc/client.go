// Package updatesrc adapts the shared downloader to the legacy Wails updater.
package updatesrc

import (
	transfer "github.com/clip-rss/clip/internal/download"
	"net/http"
	"net/url"
)

// Proxy keeps the legacy API while using the shared live proxy resolver.
type Proxy struct{ transfer.Proxy }

func (p *Proxy) proxyFunc() func(*http.Request) (*url.URL, error) { return p.Proxy.ProxyFunc() }
func NewClient(proxy *Proxy) *http.Client {
	if proxy == nil {
		return transfer.NewClient(nil)
	}
	return transfer.NewClient(&proxy.Proxy)
}
