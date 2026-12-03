// Package i18n formats backend messages from the shared application catalogs.
package i18n

import (
	"errors"
	"fmt"
	catalog "github.com/clip-rss/clip/internal/i18n/catalog"
	"strings"
)

const (
	English            = "en"
	SimplifiedChinese  = "zh-CN"
	TraditionalChinese = "zh-TW"
)

var messages = map[string]map[string]string{
	English:            catalog.BackendMessages("en"),
	SimplifiedChinese:  catalog.BackendMessages("zh"),
	TraditionalChinese: catalog.BackendMessages("zh-TW"),
}

// Normalize converts locale names to canonical supported language tags.
func Normalize(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(lang, "_", "-")))
	if idx := strings.IndexAny(lang, ".@"); idx >= 0 {
		lang = lang[:idx]
	}
	switch {
	case lang == "zh-tw", strings.HasPrefix(lang, "zh-tw-"),
		lang == "zh-hk", strings.HasPrefix(lang, "zh-hk-"),
		lang == "zh-mo", strings.HasPrefix(lang, "zh-mo-"),
		strings.HasPrefix(lang, "zh-hant"):
		return TraditionalChinese
	case lang == "zh", lang == "zh-cn", strings.HasPrefix(lang, "zh-cn-"),
		lang == "zh-sg", strings.HasPrefix(lang, "zh-sg-"),
		strings.HasPrefix(lang, "zh-hans"):
		return SimplifiedChinese
	}
	return English
}

// IsChinese reports whether notifications should use Chinese punctuation.
func IsChinese(lang string) bool {
	return UsesChineseSeparator(lang)
}

// UsesChineseSeparator reports whether Chinese list punctuation should be used.
// Both Simplified and Traditional Chinese use the ideographic comma.
func UsesChineseSeparator(lang string) bool {
	normalized := Normalize(lang)
	return normalized == SimplifiedChinese || normalized == TraditionalChinese
}

func isSimplifiedChinese(lang string) bool {
	return Normalize(lang) == SimplifiedChinese
}

// T returns a translated message. Missing keys intentionally fall back to the
// key itself so a newly added backend message is diagnosable during development.
func T(lang, key string, args ...any) string {
	lang = Normalize(lang)
	template, ok := messages[lang][key]
	if !ok {
		if lang == TraditionalChinese {
			template, ok = messages[SimplifiedChinese][key]
		}
	}
	if !ok {
		template, ok = messages[English][key]
		if !ok {
			return key
		}
	}
	if len(args) == 0 {
		return template
	}
	return fmt.Sprintf(template, args...)
}

// Error creates a localized user-facing error while retaining the underlying
// cause for errors.Is/errors.As and diagnostics.
func Error(lang, key string, cause error, args ...any) error {
	message := T(lang, key, args...)
	if cause == nil {
		return errors.New(message)
	}
	return fmt.Errorf("%s: %w", message, cause)
}

type localizedError struct {
	message string
	cause   error
}

func (e localizedError) Error() string { return e.message }
func (e localizedError) Unwrap() error { return e.cause }

// LocalizeError translates known backend phrases in an existing error chain.
// It is used at API boundaries for errors produced by lower-level packages
// that predate backend i18n; unknown diagnostic text is left untouched.
func LocalizeError(lang string, err error) error {
	if err == nil || isSimplifiedChinese(lang) {
		return err
	}
	message := err.Error()
	for _, replacement := range legacyPhraseKeys {
		message = strings.ReplaceAll(message, replacement.phrase, T(lang, replacement.key))
	}
	if message == err.Error() {
		return err
	}
	return localizedError{message: message, cause: err}
}

type phraseTranslation struct {
	phrase string
	key    string
}

// Longer phrases must precede their shorter substrings.
var legacyPhraseKeys = []phraseTranslation{
	{"必须使用 https：WebDAV 的账号密码随每个请求发送，明文 http 会在链路上暴露", "webdav.insecureHTTP"},
	{"服务器返回的内容无法解析，请确认地址指向 WebDAV 路径", "webdav.badWebDAVPath"},
	{"服务器返回了意外的重定向，请检查地址是否为 WebDAV 路径", "webdav.redirect"},
	{"资源被锁定，可能有其他客户端正在写入", "webdav.locked"},
	{"认证失败，请检查用户名与密码", "webdav.authFailed"},
	{"feed url is empty", "feed.urlEmpty"},
	{"empty feed response", "feed.emptyResponse"},
	{"category name is empty", "category.nameEmpty"},
	{"opml content is empty", "opml.contentEmpty"},
	{"application not available", "app.unavailable"},
	{"代理地址或端口无效", "proxy.invalid"},
	{"代理地址格式错误", "proxy.invalidAddress"},
	{"代理连接失败", "proxy.connectionFailed"},
	{"服务器地址不能为空", "webdav.urlEmpty"},
	{"服务器地址格式错误", "webdav.invalidAddress"},
	{"服务器地址必须以 https:// 开头", "webdav.httpsRequired"},
	{"服务器地址缺少主机名", "webdav.hostRequired"},
	{"无法连接服务器", "webdav.networkFailure"},
	{"读取响应失败", "webdav.readResponseFailed"},
	{"服务器返回的内容无法解析", "webdav.badResponse"},
	{"服务器未返回资源信息", "webdav.noResourceInfo"},
	{"上级目录不存在", "webdav.parentMissing"},
	{"远端已被其他设备修改", "webdav.remoteChanged"},
	{"网盘空间不足", "webdav.insufficientStorage"},
	{"服务器内部错误", "webdav.serverError"},
	{"请求被服务器拒绝", "webdav.requestRejected"},
	{"路径不能包含 ..", "webdav.pathTraversal"},
	{"资源不存在", "webdav.notFound"},
	{"服务器不支持该操作", "webdav.unsupported"},
	{"文件超出服务器允许的大小", "webdav.tooLarge"},
	{"请求过于频繁，请稍后再试", "webdav.rateLimited"},
	{"生成 OPML 失败", "backup.generateOPMLFailed"},
	{"创建备份目录失败", "backup.createDirectoryFailed"},
	{"上传备份失败", "backup.uploadFailed"},
	{"列出备份失败", "backup.listFailed"},
	{"下载备份失败", "backup.downloadFailed"},
	{"导入 OPML 失败", "backup.importFailed"},
	{"删除备份失败", "backup.deleteFailed"},
	{"无效的备份 ID", "backup.invalidID"},
	{"同步密码已失效，请重新输入", "secret.credentialsLost"},
}
