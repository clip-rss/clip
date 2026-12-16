// Package summary turns an article into a short bullet summary through a
// user-configured language model. It has no database or UI dependency; the API
// layer owns configuration, caching and localization.
//
// v1 speaks the OpenAI-compatible chat completions shape with a configurable
// base URL, which covers OpenAI, DeepSeek, Moonshot, SiliconFlow, OpenRouter and
// local servers (Ollama/LM Studio/vLLM). Anthropic and Gemini are later adapters
// behind the same Provider interface.
package summary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/clip-rss/clip/internal/fetcher"
	"github.com/clip-rss/clip/internal/reading"
)

// promptVersion invalidates cached summaries when the prompt changes. Bump it
// whenever systemPrompt or the request shape changes meaningfully.
const promptVersion = 1

// DefaultMaxChars bounds how much article text is sent to the model. Roughly
// 4k–8k tokens; Chinese is denser per character.
const DefaultMaxChars = 12000

// MinMaxChars is the smallest meaningful cap. Positive values below it are
// raised to it when saved; zero means no cap at all.
const MinMaxChars = 1000

// RequestTimeout is the whole-request upper bound for one summary call. It is
// deliberately generous so slow local models finish; the configured 20s fetch
// default would truncate nearly every non-streaming LLM request.
const RequestTimeout = 90 * time.Second

// TargetLanguage constrains the output language. "follow" asks the model to
// match the article's own language; otherwise a locale tag is used.
const Follow = "follow"

// ErrNotConfigured is returned when base URL or model is empty.
var ErrNotConfigured = errors.New("AI summary is not configured")

// Config is the persisted summary configuration.
type Config struct {
	BaseURL string `json:"baseURL"`
	Model   string `json:"model"`
	// APIKey is stored encrypted by the API layer; the provider receives the
	// decrypted value and never logs or echoes it.
	APIKey    string `json:"-"`
	Language  string `json:"language"`
	MaxChars  int    `json:"maxChars"`
	PromptVer int    `json:"promptVersion"`
}

// Configured reports whether enough settings exist to send a request.
func (c Config) Configured() bool {
	return strings.TrimSpace(c.BaseURL) != "" && strings.TrimSpace(c.Model) != ""
}

// CacheKey is the configuration tuple that identifies a cached summary: a
// different model, language or prompt version yields a new row.
func (c Config) CacheKey() (provider, model string, version int, language string) {
	return "openai-compatible", strings.TrimSpace(c.Model), promptVersion, NormalizeLanguage(c.Language)
}

// NormalizeLanguage maps a stored language preference to a cache-key token.
func NormalizeLanguage(language string) string {
	switch strings.TrimSpace(strings.ToLower(language)) {
	case Follow, "":
		return Follow
	case "zh", "zh-cn":
		return "zh-CN"
	case "zh-tw", "zh-hk", "zh-hant":
		return "zh-TW"
	default:
		return "en"
	}
}

// PromptVersion is the current prompt version, exposed for cache bookkeeping.
func PromptVersion() int { return promptVersion }

// ClampMaxChars normalizes a requested input cap: zero or less means no cap,
// a positive value below MinMaxChars is raised to it, and anything above
// DefaultMaxChars is lowered to it.
func ClampMaxChars(limit int) int {
	switch {
	case limit <= 0:
		return 0
	case limit < MinMaxChars:
		return MinMaxChars
	case limit > DefaultMaxChars:
		return DefaultMaxChars
	}
	return limit
}

// Provider generates a summary. Implementations are stateless and safe for
// concurrent use.
type Provider interface {
	// Name identifies the provider for logging and the cache key.
	Name() string
	// Summarize returns Markdown bullet points. title and text are plain text.
	Summarize(ctx context.Context, cfg Config, title, text string) (string, error)
}

// OpenAICompatible is the v1 Provider over /chat/completions.
type OpenAICompatible struct {
	Client *fetcher.Client
}

func (p *OpenAICompatible) Name() string { return "openai-compatible" }

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Summarize sends one non-streaming chat completion and extracts the text.
func (p *OpenAICompatible) Summarize(ctx context.Context, cfg Config, title, text string) (string, error) {
	if !cfg.Configured() {
		return "", ErrNotConfigured
	}
	if p.Client == nil {
		return "", errors.New("summary: HTTP client unavailable")
	}
	body, err := json.Marshal(chatRequest{
		Model: strings.TrimSpace(cfg.Model),
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt(cfg.Language)},
			{Role: "user", Content: userPrompt(title, text)},
		},
		Temperature: 0.3,
		MaxTokens:   512,
	})
	if err != nil {
		return "", fmt.Errorf("summary: encode request: %w", err)
	}
	headers := map[string]string{}
	if key := strings.TrimSpace(cfg.APIKey); key != "" {
		headers["Authorization"] = "Bearer " + key
	}
	respBody, _, err := p.Client.Post(ctx, endpoint(cfg.BaseURL), body, headers, RequestTimeout)
	if err != nil {
		return "", err
	}
	var parsed chatResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("summary: decode response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("summary: empty choices")
	}
	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return "", errors.New("summary: empty response")
	}
	return content, nil
}

// endpoint appends /chat/completions unless the base URL already names it.
func endpoint(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

// systemPrompt follows the configured output language. The instructions are
// English because that is where models follow format constraints most reliably,
// especially small local ones; the output language is stated explicitly and the
// language names keep their native script.
func systemPrompt(language string) string {
	var languageRule string
	switch NormalizeLanguage(language) {
	case "zh-CN":
		languageRule = "Write the entire summary in Simplified Chinese (简体中文)."
	case "zh-TW":
		languageRule = "Write the entire summary in Traditional Chinese (繁體中文)."
	case "en":
		languageRule = "Write the entire summary in English."
	default:
		languageRule = "Write the entire summary in the same language as the article text."
	}
	return "You are a careful summarizer. Summarize only the article text the user provides; " +
		"never add facts that are not in it. " +
		"Return 3 to 5 bullet points, one per line, as a Markdown unordered list. " +
		"Keep key people, events, conclusions and numbers; ignore ads, copyright notices and navigation text. " +
		languageRule
}

func userPrompt(title, text string) string {
	if strings.TrimSpace(title) == "" {
		return text
	}
	return "标题：" + title + "\n\n正文：\n" + text
}

// PlainText flattens article HTML into plain text with paragraph breaks. It
// reuses the reader's block parser rather than stripping tags with a regex, so
// list markers, table cells and quotes keep their structure. The returned bool
// reports whether the text was truncated to limit runes; a limit of zero or
// less sends the whole text.
func PlainText(html string, limit int) (string, bool) {
	blocks := reading.Parse(html)
	var builder strings.Builder
	for _, line := range FlattenBlocks(blocks) {
		if builder.Len() > 0 {
			builder.WriteString("\n\n")
		}
		builder.WriteString(line)
	}
	text := strings.TrimSpace(builder.String())
	runes := []rune(text)
	if limit <= 0 || len(runes) <= limit {
		return text, false
	}
	return string(runes[:limit]), true
}

// FlattenBlocks joins block text with single newlines, preserving headings,
// list markers and table rows as separate lines.
func FlattenBlocks(blocks []reading.Block) []string {
	lines := make([]string, 0, len(blocks))
	var walk func([]reading.Block)
	walk = func(blocks []reading.Block) {
		for _, block := range blocks {
			if block.Table > 0 {
				for _, cell := range block.Cells {
					walk(cell.Blocks)
				}
				continue
			}
			if text := strings.TrimSpace(block.Prefix + block.Text); text != "" {
				lines = append(lines, text)
			}
			walk(block.Blocks)
			for _, cell := range block.Cells {
				walk(cell.Blocks)
			}
		}
	}
	walk(blocks)
	return lines
}
