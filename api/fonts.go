package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/fonts"
	"github.com/clip-rss/clip/internal/lifetime"
	"github.com/clip-rss/clip/internal/logging"
)

// 远程字体目录清单 URL：clip-font 仓库**最新 release** 里的 manifest.json。
//
// 用 release 资产而不是 main 分支那份：仓库里的 manifest 版本不固定，可能与已发布
// 的字体资产不一致（仓库更新了、还没打 tag，清单就会指向尚不存在的文件）。
// release 里的清单与它描述的那批资产是同一个 tag，天然自洽。
//
// ⚠️ 两份清单的 files[].file 形态不同：release 版带目录前缀（lxgw-wenkai/xxx.ttf），
// 而 release 资产是扁平裸名，直接拼接会 404。assetName() 统一取 basename 兜住这个差异。
const fontCatalogURL = "https://github.com/clip-rss/clip-font/releases/latest/download/manifest.json"

// FontFile 单个字体文件（一个字重）。
type FontFile struct {
	Style  string `json:"style,omitempty"` // OTF 专用变体名，如 Regular / ConRegular / Bold
	Weight int    `json:"weight"`          // 字重数值：300 / 400 / 500 / 700
	Format string `json:"format"`          // ttf | otf
	File   string `json:"file"`            // 清单内路径；拼下载地址前须经 assetName 取 basename
	Size   int64  `json:"size"`            // 字节数
	SHA256 string `json:"sha256"`          // 下载后校验用
}

// FontDef 一个可安装的字体族。
type FontDef struct {
	ID          string     `json:"id"`          // 稳定标识，如 lxgw-wenkai
	Name        string     `json:"name"`        // 显示名（中文），如「霞鹜文楷」
	Family      string     `json:"family"`      // postscript family，如 LXGW WenKai
	Version     string     `json:"version"`     // 字体版本号，非仓库 tag
	License     string     `json:"license"`     // 许可证名，如 SIL OFL 1.1
	LicenseFile string     `json:"licenseFile"` // 仓库内许可证文本路径
	URL         string     `json:"url"`         // 下载前缀（…/releases/latest/download）
	Preview     string     `json:"preview"`     // 仓库内样张图相对路径（如 lxgw-wenkai/preview.png）；缺失时前端不显示「预览」入口
	Files       []FontFile `json:"files"`       // 该族的字重文件
}

// FontCatalog 字体仓库的目录清单。
type FontCatalog struct {
	Version int       `json:"version"`
	Release string    `json:"release"`
	Fonts   []FontDef `json:"fonts"`
}

// fontCatalogVersion 是本构建期望的清单 schema 版本（clip-font 顶层 version 字段）。
//
// 上游只在「字段语义变化、旧 App 会解析坏」时递增它（约定见 clip-font 的 updateFont
// skill）。这里**只记录不拦截**：硬失败等于把发布方控制的字段变成字体库的远程开关 ——
// 上游只是递增版本、形状却没变时，功能会对所有未更新的 App 直接死掉，比它要解决的问题更糟。
const fontCatalogVersion = 1

// FontService 远程字体目录服务。
type FontService struct {
	operations     lifetime.Group
	fetch          *fetcher.Client
	dl             *http.Client
	catalogURL     string
	previewBaseURL string
	// fontDir 覆盖字体根目录，仅测试用；空值时用 fonts.Dir()。
	fontDir       string
	ctx           context.Context
	emit          func(string, any)
	openDirectory func(string) error
}

// ConfigureFontSources lets the isolated desktop review use a local catalog
// and preview fixture. Live assembly retains the established clip-font URLs.
func ConfigureFontSources(s *FontService, catalogURL, previewBaseURL string) {
	s.catalogURL, s.previewBaseURL = catalogURL, previewBaseURL
}

// NewFontService 创建 FontService。fetch 用于拉清单（复用抓取的代理 / UA / 超时），
// dl 用于下字体资产（updatesrc 的弱网客户端），两者用途不同故分开注入。
func NewFontService(fetch *fetcher.Client, dl *http.Client) *FontService {
	return NewFontServiceWithPlatform(fetch, dl, defaultFontPlatform())
}

type FontPlatform struct {
	Context       context.Context
	Directory     string
	Emit          func(string, any)
	OpenDirectory func(string) error
}

func NewFontServiceWithPlatform(fetch *fetcher.Client, dl *http.Client, platform FontPlatform) *FontService {
	// Catalogs follow the same GitHub redirects and live proxy as font assets.
	// Keep feed request timeouts independent from this download workflow.
	if dl != nil {
		fetch = fetcher.NewClient(fetcher.WithHTTPClient(dl))
	}
	return &FontService{fetch: fetch, dl: dl, catalogURL: fontCatalogURL, fontDir: platform.Directory, ctx: platform.Context, emit: platform.Emit, openDirectory: platform.OpenDirectory}
}
func (s *FontService) requestContext() context.Context {
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

// FetchFontCatalog 拉取并解析远程字体目录清单。
func (s *FontService) FetchFontCatalog() (*FontCatalog, error) {
	return FetchFontCatalogContext(s.requestContext(), s)
}

// FetchFontCatalogContext gives native views a per-request cancellation scope
// without changing the legacy bound API.
func FetchFontCatalogContext(parent context.Context, s *FontService) (*FontCatalog, error) {
	ctx, done, err := s.operations.Begin(parent)
	if err != nil {
		return nil, err
	}
	defer done()
	cat, err := s.fetchFontCatalog(ctx)
	if err != nil {
		return nil, err
	}
	// Backfill display names for families installed before the sidecar existed.
	s.recordInstalledNames(cat)
	return cat, nil
}

// recordInstalledNames writes the catalog display name into each installed
// family's sidecar when it is missing or stale. The name is display-only
// metadata; a write failure must not fail the catalog request.
func (s *FontService) recordInstalledNames(cat *FontCatalog) {
	dir, err := s.installDir()
	if err != nil {
		return
	}
	installed, err := fonts.List(dir)
	if err != nil {
		return
	}
	names := make(map[string]string, len(cat.Fonts))
	for _, def := range cat.Fonts {
		if name := strings.TrimSpace(def.Name); name != "" {
			names[def.ID] = name
		}
	}
	for _, item := range installed {
		name, ok := names[item.ID]
		if !ok || name == item.Name {
			continue
		}
		if err := fonts.WriteInfo(dir, item.ID, name); err != nil {
			logging.Warnf("fonts", "record display name for %s: %v", item.ID, err)
		}
	}
}

func (s *FontService) fetchFontCatalog(ctx context.Context) (*FontCatalog, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	body, _, err := s.fetch.Get(ctx, s.catalogURL)
	if err != nil {
		return nil, err
	}
	var cat FontCatalog
	if err := json.Unmarshal(body, &cat); err != nil {
		return nil, fmt.Errorf("fonts: parse catalog: %w", err)
	}
	if cat.Version != fontCatalogVersion {
		// 不返回错误，理由见 fontCatalogVersion 的注释。日志是排查「某几个文件 404」
		// 类症状时唯一能说明「上游换 schema 了」的线索。
		logging.Printf("fonts", "catalog schema version %d, this build expects %d — continuing",
			cat.Version, fontCatalogVersion)
	}
	return &cat, nil
}

// FontDownloadProgressEvent 是字体下载进度事件名，消费方见
// cmd/business_events.go。
const FontDownloadProgressEvent = "fonts:download:progress"

// DownloadFont 把指定字体族的全部字重下载到本地字体目录的 <id>/ 子目录下
// （按字体族分目录）并逐个校验 SHA256。已存在且校验通过的文件跳过，重复调用不会重下。
//
// 目录现取现用、不缓存：清单可能随 release 更新，缓存会让「装某款字体」和「看到它
// 在列表里」的版本错位。进度按累计字节数推送 FontDownloadProgressEvent。
func (s *FontService) DownloadFont(id string) error {
	return DownloadFontContext(s.requestContext(), s, id)
}

func DownloadFontContext(parent context.Context, s *FontService, id string) error {
	ctx, done, err := s.operations.Begin(parent)
	if err != nil {
		return err
	}
	defer done()
	cat, err := s.fetchFontCatalog(ctx)
	if err != nil {
		return err
	}
	var def *FontDef
	for i := range cat.Fonts {
		if cat.Fonts[i].ID == id {
			def = &cat.Fonts[i]
			break
		}
	}
	if def == nil {
		return fmt.Errorf("fonts: unknown font id %q", id)
	}

	files := make([]fonts.File, 0, len(def.Files))
	for _, f := range def.Files {
		name := assetName(f.File)
		if name == "" {
			return fmt.Errorf("fonts: %s has invalid file name %q", id, f.File)
		}
		files = append(files, fonts.File{
			URL:    strings.TrimSuffix(def.URL, "/") + "/" + name,
			Name:   name,
			SHA256: f.SHA256,
			Size:   f.Size,
		})
	}

	dir, err := s.installDir()
	if err != nil {
		return err
	}
	if err := fonts.Download(ctx, s.dl, dir, def.ID, files, func(done, total int64) {
		if ctx.Err() == nil {
			emitFontProgress(s.emit, id, done, total)
		}
	}); err != nil {
		return err
	}
	// Records the display name so views without the remote catalog can label
	// the family. Metadata only: failure must not turn a good install into a
	// failed one.
	if err := fonts.WriteInfo(dir, def.ID, def.Name); err != nil {
		logging.Warnf("fonts", "record display name for %s: %v", def.ID, err)
	}
	return nil
}

// StopFontRequests is assembly-only and waits for download cleanup and callbacks.
func StopFontRequests(s *FontService) {
	if s != nil {
		s.operations.Stop()
	}
}

// installDir 返回字体根目录：测试注入的 fontDir 优先，否则用 fonts.Dir()。
func (s *FontService) installDir() (string, error) {
	if s.fontDir != "" {
		return s.fontDir, nil
	}
	return fonts.Dir()
}

// ListInstalledFonts 扫描本地字体根目录，返回已安装的字体族清单（含每个文件的
// 名字与大小，以及整族体积）。清单由目录扫描得出，无安装元数据。
func (s *FontService) ListInstalledFonts() ([]fonts.Installed, error) {
	dir, err := s.installDir()
	if err != nil {
		return nil, err
	}
	return fonts.List(dir)
}

// FetchFontPreviewContext uses the same repository and proxy as the legacy
// preview. Catalog paths cannot redirect a preview to an arbitrary host.
func FetchFontPreviewContext(parent context.Context, s *FontService, id string) ([]byte, error) {
	ctx, done, err := s.operations.Begin(parent)
	if err != nil {
		return nil, err
	}
	defer done()
	catalog, err := s.fetchFontCatalog(ctx)
	if err != nil {
		return nil, err
	}
	for _, font := range catalog.Fonts {
		if font.ID != id {
			continue
		}
		name := strings.TrimSpace(font.Preview)
		if name == "" || strings.ContainsAny(name, ":\\?#") || strings.HasPrefix(name, "/") || path.Clean(name) != name || strings.HasPrefix(name, "../") {
			return nil, fmt.Errorf("fonts: invalid preview path")
		}
		base := s.previewBaseURL
		if base == "" {
			base = "https://raw.githubusercontent.com/clip-rss/clip-font/main/"
		}
		data, _, err := s.fetch.Get(ctx, base+name)
		return data, err
	}
	return nil, fmt.Errorf("fonts: unknown font id %q", id)
}

// DeleteFont 删除指定字体族的整目录（卸载）。目标不存在时返回 nil（幂等）。
// id 来自远端清单，路径安全校验在 fonts.Remove 内完成。
func (s *FontService) DeleteFont(id string) error {
	dir, err := s.installDir()
	if err != nil {
		return err
	}
	return fonts.Remove(dir, id)
}

// OpenFontDirectory 在系统文件管理器中打开指定字体族的安装目录
// （<fontsDir>/<id>）。路径的唯一定义在后端（同 OpenLogDir 的既有原则），
// 前端不重复拼接；打开交给系统默认的文件管理器（Explorer / Finder / xdg-open）。
func (s *FontService) OpenFontDirectory(id string) error {
	dir, err := s.installDir()
	if err != nil {
		return err
	}
	target, err := fonts.FamilyDir(dir, id)
	if err != nil {
		return err
	}
	if s.openDirectory == nil {
		return fmt.Errorf("fonts: app not initialized, cannot open directory")
	}
	return s.openDirectory(target)
}

// assetName 取清单里 files[].file 的裸文件名。
//
// release 清单写的是带目录前缀的仓库内路径（lxgw-wenkai/LXGWWenKai-Regular.ttf），
// 而 release 资产是扁平裸名，只有 basename 才拼得出不会 404 的地址。
// 用 path 而非 filepath：这里处理的是 URL 路径，分隔符恒为 "/"，与宿主平台无关。
func assetName(file string) string {
	name := path.Base(strings.TrimSpace(file))
	if name == "." || name == ".." || name == "/" {
		return ""
	}
	if strings.ContainsAny(name, `/\`) {
		return ""
	}
	return name
}

// emitFontProgress 推一条下载进度事件。percent 由后端算好，前端不必处理 total 为 0
// （资产大小未知）时的兜底。与 emitRestoreProgress 同构。
func emitFontProgress(emit func(string, any), id string, downloaded, total int64) {
	if emit == nil {
		return
	}
	percent := 0
	if total > 0 {
		percent = int(downloaded * 100 / total)
	}
	if percent > 100 {
		percent = 100
	}
	emit(FontDownloadProgressEvent, map[string]any{
		"id":         id,
		"downloaded": downloaded,
		"total":      total,
		"percent":    percent,
	})
}
