package api

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/i18n"
	"github.com/clip-rss/clip/internal/lifetime"
	"github.com/clip-rss/clip/internal/logging"
	"github.com/clip-rss/clip/internal/secret"
	"github.com/clip-rss/clip/internal/store"
	"github.com/clip-rss/clip/internal/summary"
)

// aiSummaryKey 是 AI 摘要配置在 settings 键值表中的键名。
const aiSummaryKey = "ai_summary"

// SummaryService 负责读取文章正文、调用大模型生成摘要，并按配置四元组缓存。
//
// 配置整体以一个 JSON 落库（baseURL/model/加密后的 apiKey/language/maxChars），
// 不受 Settings 只能放标量的限制（见 store.Settings 的可比较性约束）。
type SummaryService struct {
	operations lifetime.Group
	ctx        context.Context
	store      *store.Store
	provider   summary.Provider

	// cipher 为 nil 表示凭据加密不可用；此时仍允许无 key 的本地模型，但一旦
	// 需要保存或读取 key 就返回明确错误，而不是崩在 nil 解引用上。
	cipher *secret.Cipher
}

// NewSummaryService 创建摘要服务。provider 与 cipher 均可为 nil：
// provider 为 nil 时 Generate 返回「不可用」，cipher 为 nil 时允许空 key。
func NewSummaryService(st *store.Store, provider summary.Provider, cipher *secret.Cipher) *SummaryService {
	return &SummaryService{store: st, provider: provider, cipher: cipher}
}

// SummaryConfigView 是返回给设置页的配置视图，apiKey 只暴露是否已设置。
type SummaryConfigView struct {
	BaseURL   string `json:"baseURL"`
	Model     string `json:"model"`
	Language  string `json:"language"`
	MaxChars  int    `json:"maxChars"`
	HasAPIKey bool   `json:"hasApiKey"`
}

// SummaryConfigInput 是设置页提交的表单；apiKey 为空串表示保持原值不变。
type SummaryConfigInput struct {
	BaseURL  string `json:"baseURL"`
	Model    string `json:"model"`
	Language string `json:"language"`
	MaxChars int    `json:"maxChars"`
	APIKey   string `json:"apiKey"`
}

// storedSummaryConfig 是落库形态：apiKey 为密文。
type storedSummaryConfig struct {
	BaseURL       string `json:"baseURL"`
	Model         string `json:"model"`
	EncryptedKey  string `json:"apiKey"`
	Language      string `json:"language"`
	MaxChars      int    `json:"maxChars"`
	PromptVersion int    `json:"promptVersion"`
}

// GetSummaryConfig 读取配置视图（不含明文 key）。
func (s *SummaryService) GetSummaryConfig() (SummaryConfigView, error) {
	stored, _, err := s.readConfig()
	if err != nil {
		if errors.Is(err, errSummaryConfigMissing) {
			return SummaryConfigView{Language: summary.Follow, MaxChars: summary.DefaultMaxChars}, nil
		}
		return SummaryConfigView{}, backendError(s.store, err)
	}
	return SummaryConfigView{
		BaseURL: stored.BaseURL, Model: stored.Model, Language: stored.Language,
		MaxChars: stored.MaxChars, HasAPIKey: stored.EncryptedKey != "",
	}, nil
}

var errSummaryConfigMissing = errors.New("summary config missing")

// readConfig 读取并解密配置。返回明文 key 供生成时使用；视图/保存路径忽略它。
func (s *SummaryService) readConfig() (storedSummaryConfig, string, error) {
	var stored storedSummaryConfig
	ok, err := s.store.GetJSONSetting(aiSummaryKey, &stored)
	if err != nil {
		return stored, "", err
	}
	if !ok {
		return stored, "", errSummaryConfigMissing
	}
	if stored.MaxChars <= 0 {
		stored.MaxChars = summary.DefaultMaxChars
	}
	if strings.TrimSpace(stored.Language) == "" {
		stored.Language = summary.Follow
	}
	key := ""
	if stored.EncryptedKey != "" {
		if s.cipher == nil {
			return stored, "", credentialStoreUnavailable(s.store)
		}
		key, err = s.cipher.Decrypt(stored.EncryptedKey)
		if err != nil {
			return stored, "", err
		}
	}
	return stored, key, nil
}

// SaveSummaryConfig 校验并保存配置。apiKey 为空时保留原密文。
func (s *SummaryService) SaveSummaryConfig(input SummaryConfigInput) error {
	baseURL := strings.TrimSpace(input.BaseURL)
	model := strings.TrimSpace(input.Model)
	if err := validateSummaryBaseURL(baseURL); err != nil {
		return backendError(s.store, err)
	}
	if model == "" {
		return backendError(s.store, i18n.Error(backendLanguage(s.store), "summary.modelRequired", nil))
	}

	var stored storedSummaryConfig
	if ok, err := s.store.GetJSONSetting(aiSummaryKey, &stored); err != nil {
		return backendError(s.store, err)
	} else if !ok {
		stored = storedSummaryConfig{Language: summary.Follow, MaxChars: summary.DefaultMaxChars}
	}
	if input.APIKey != "" {
		if s.cipher == nil {
			return backendError(s.store, credentialStoreUnavailable(s.store))
		}
		encrypted, err := s.cipher.Encrypt(input.APIKey)
		if err != nil {
			return backendError(s.store, err)
		}
		stored.EncryptedKey = encrypted
	}
	stored.BaseURL = baseURL
	stored.Model = model
	stored.Language = summary.NormalizeLanguage(input.Language)
	if input.MaxChars > 0 {
		maxChars := input.MaxChars
		if maxChars < 1000 {
			maxChars = 1000
		}
		if maxChars > summary.DefaultMaxChars {
			maxChars = summary.DefaultMaxChars
		}
		stored.MaxChars = maxChars
	} else if stored.MaxChars <= 0 {
		stored.MaxChars = summary.DefaultMaxChars
	}
	stored.PromptVersion = summary.PromptVersion()
	return backendError(s.store, s.store.SetJSONSetting(aiSummaryKey, stored))
}

// ClearSummaryConfig 删除配置（含密文）。已生成的摘要缓存保留：重新配置同一端点、
// 模型与语言后仍可复用，缓存也不进云备份。
func (s *SummaryService) ClearSummaryConfig() error {
	return backendError(s.store, s.store.DeleteSetting(aiSummaryKey))
}

// SummaryConfig 返回运行时使用的配置（含明文 key），供生成使用。
func (s *SummaryService) SummaryConfig() (summary.Config, bool, error) {
	stored, key, err := s.readConfig()
	if err != nil {
		if errors.Is(err, errSummaryConfigMissing) {
			return summary.Config{}, false, nil
		}
		return summary.Config{}, false, backendError(s.store, err)
	}
	cfg := summary.Config{
		BaseURL: stored.BaseURL, Model: stored.Model, APIKey: key,
		Language: stored.Language, MaxChars: stored.MaxChars, PromptVer: stored.PromptVersion,
	}
	return cfg, cfg.Configured(), nil
}

// SummarizeResult 是一次摘要生成的结果。
type SummarizeResult struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
	Cached    bool   `json:"cached"`
}

// Generate 为文章生成摘要。force 为 false 时优先命中缓存；true 时重新请求。
//
// 文本来源优先级：Readability 全文 → 订阅源正文 → 标题 + 摘要。生成成功后按配置
// 四元组落库，并清理同文章其它配置的旧行。
func (s *SummaryService) Generate(id int64, force bool) (SummarizeResult, error) {
	return GenerateSummaryContext(s.ctx, s, id, force)
}

func GenerateSummaryContext(parent context.Context, s *SummaryService, id int64, force bool) (SummarizeResult, error) {
	request, done, err := s.operations.Begin(parent)
	if err != nil {
		return SummarizeResult{}, err
	}
	defer done()
	lang := backendLanguage(s.store)

	cfg, configured, err := s.SummaryConfig()
	if err != nil {
		return SummarizeResult{}, err
	}
	if !configured {
		return SummarizeResult{}, i18n.Error(lang, "summary.notConfigured", nil)
	}

	item, err := s.store.GetItem(id)
	if err != nil {
		return SummarizeResult{}, backendError(s.store, err)
	}

	provider, model, version, language := cfg.CacheKey()
	if !force {
		if cached, err := s.store.GetItemSummary(id, provider, model, version, language); err == nil {
			return SummarizeResult{Text: cached.Text, Cached: true}, nil
		} else if !errors.Is(err, store.ErrItemSummaryNotFound) {
			return SummarizeResult{}, backendError(s.store, err)
		}
	}

	if s.provider == nil {
		return SummarizeResult{}, i18n.Error(lang, "summary.unavailable", nil)
	}

	text, source, truncated := summaryInput(item, cfg.MaxChars)
	if strings.TrimSpace(text) == "" {
		return SummarizeResult{}, i18n.Error(lang, "summary.emptyContent", nil)
	}
	if truncated {
		logging.Printf("summary", "input truncated for item %d", id)
	}
	_ = source

	started := time.Now()

	result, err := s.provider.Summarize(request, cfg, item.Title, text)
	if err != nil {
		logging.Printf("summary", "generate failed for item %d model=%s: %v", id, cfg.Model, err)
		return SummarizeResult{}, summarizeError(s.store, lang, err)
	}
	if err := request.Err(); err != nil {
		return SummarizeResult{}, err
	}
	if err := s.store.SaveItemSummary(store.ItemSummary{
		ItemID: id, Provider: provider, Model: model, PromptVersion: version, Language: language, Text: result,
	}); err != nil {
		return SummarizeResult{}, backendError(s.store, err)
	}
	_ = s.store.PruneItemSummaries(id, provider, model, version, language)
	logging.Printf("summary", "generated item %d model=%s in %s", id, cfg.Model, time.Since(started))
	return SummarizeResult{Text: result, Truncated: truncated}, nil
}

// DeleteSummary 删除命中当前配置的缓存行（清空按钮）。
func (s *SummaryService) DeleteSummary(id int64) error {
	cfg, _, err := s.SummaryConfig()
	if err != nil {
		return err
	}
	provider, model, version, language := cfg.CacheKey()
	return backendError(s.store, s.store.DeleteItemSummary(id, provider, model, version, language))
}

// TestSummaryConfig 用一个极小请求校验连接。传入尚未保存的表单；apiKey 为空时
// 回落到已存密文解出的 key。
func (s *SummaryService) TestSummaryConfig(input SummaryConfigInput) error {
	return TestSummaryConfigContext(s.ctx, s, input)
}

func TestSummaryConfigContext(parent context.Context, s *SummaryService, input SummaryConfigInput) error {
	request, done, err := s.operations.Begin(parent)
	if err != nil {
		return err
	}
	defer done()
	lang := backendLanguage(s.store)

	baseURL := strings.TrimSpace(input.BaseURL)
	model := strings.TrimSpace(input.Model)
	if err := validateSummaryBaseURL(baseURL); err != nil {
		return backendError(s.store, err)
	}
	if model == "" {
		return i18n.Error(lang, "summary.modelRequired", nil)
	}
	if s.provider == nil {
		return i18n.Error(lang, "summary.unavailable", nil)
	}
	apiKey := input.APIKey
	if apiKey == "" {
		if _, storedKey, err := s.readConfig(); err == nil {
			apiKey = storedKey
		}
	}
	cfg := summary.Config{BaseURL: baseURL, Model: model, APIKey: apiKey,
		Language: summary.NormalizeLanguage(input.Language), MaxChars: summary.DefaultMaxChars}
	if _, err := s.provider.Summarize(request, cfg, "Connection test", "Reply with the single word OK."); err != nil {
		return summarizeError(s.store, lang, err)
	}
	return nil
}

// summaryInput 选择送模型的正文并截断。返回文本、来源标记与是否截断。
func summaryInput(item *store.Item, maxChars int) (string, string, bool) {
	if text, truncated := summary.PlainText(item.FullContent, maxChars); strings.TrimSpace(text) != "" {
		return text, "full", truncated
	}
	if text, truncated := summary.PlainText(item.Content, maxChars); strings.TrimSpace(text) != "" {
		return text, "content", truncated
	}
	fallback := strings.TrimSpace(strings.Join(nonEmpty(item.Title, item.Summary), "\n\n"))
	runes := []rune(fallback)
	if maxChars > 0 && len(runes) > maxChars {
		return string(runes[:maxChars]), "summary", true
	}
	return fallback, "summary", false
}

func nonEmpty(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if t := strings.TrimSpace(v); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// validateSummaryBaseURL 允许 http/https；本地地址允许 http，其它强制可解析 host。
func validateSummaryBaseURL(raw string) error {
	if raw == "" {
		return i18n.Error("", "summary.baseURLRequired", nil)
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return i18n.Error("", "summary.baseURLInvalid", nil)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return i18n.Error("", "summary.baseURLInvalid", nil)
	}
	return nil
}

// summarizeError 把提供方错误映射成可行动的用户提示，不回显响应体全文。
func summarizeError(st *store.Store, lang string, err error) error {
	switch {
	case errors.Is(err, summary.ErrNotConfigured):
		return i18n.Error(lang, "summary.notConfigured", nil)
	case fetcher.IsHTTPStatus(err, 401), fetcher.IsHTTPStatus(err, 403):
		return i18n.Error(lang, "summary.authFailed", err)
	case fetcher.IsHTTPStatus(err, 404):
		return i18n.Error(lang, "summary.notFound", err)
	case fetcher.IsHTTPStatus(err, 429):
		return i18n.Error(lang, "summary.rateLimited", err)
	case errors.Is(err, context.DeadlineExceeded):
		return i18n.Error(lang, "summary.timeout", err)
	}
	var httpErr *fetcher.HTTPError
	if errors.As(err, &httpErr) && httpErr.Code >= 500 {
		return i18n.Error(lang, "summary.serverError", err)
	}
	return i18n.Error(lang, "summary.failed", err)
}

func StopSummaryRequests(s *SummaryService) {
	if s != nil {
		s.operations.Stop()
	}
}
