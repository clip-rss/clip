// Package i18n shares the existing message catalogs with the native Go UI.
// Keep translations in locales/*.json so both application entries read the
// same source, including while the Wails comparison entry remains available.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	nativei18n "github.com/egoist/mygo/i18n"
)

//go:embed locales/*.json
var files embed.FS

var catalogs = loadCatalogs()

var registerNative sync.Once

// RegisterNativeCatalog supplies framework accessibility translations from the
// same JSON files. MyGo reads its flat mygo.* overrides and ignores UI groups.
func RegisterNativeCatalog() {
	registerNative.Do(func() {
		locales, err := fs.Sub(files, "locales")
		if err != nil {
			panic(err)
		}
		catalog, err := nativei18n.NewCatalog(locales, "en")
		if err != nil {
			panic(err)
		}
		nativei18n.Register(catalog)
	})
}

// BackendMessages returns a copy of the backend group. Dotted backend keys
// retain their existing identity and fmt placeholders for Go API consumers.
// The JSON catalogs are the sole translation source for both entry points.
func BackendMessages(language string) map[string]string {
	group, ok := catalogs[Language(language)]["backend"].(map[string]any)
	if !ok {
		panic("missing backend message catalog: " + language)
	}
	result := make(map[string]string, len(group))
	for key, value := range group {
		message, ok := value.(string)
		if !ok {
			panic("invalid backend message: " + key)
		}
		result[key] = message
	}
	return result
}

func loadCatalogs() map[string]map[string]any {
	result := make(map[string]map[string]any)
	for _, language := range []string{"zh", "zh-TW", "en"} {
		data, err := files.ReadFile("locales/" + language + ".json")
		if err != nil {
			panic(err)
		}
		var messages map[string]any
		if err := json.Unmarshal(data, &messages); err != nil {
			panic(fmt.Errorf("load %s messages: %w", language, err))
		}
		result[language] = messages
	}
	return result
}

// Language maps persisted preferences and platform locale tags to Clip IDs.
func Language(tag string) string {
	tag = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(tag), "_", "-"))
	if index := strings.IndexAny(tag, ".@"); index >= 0 {
		tag = tag[:index]
	}
	for _, prefix := range []string{"zh-tw", "zh-hk", "zh-mo", "zh-hant"} {
		if tag == prefix || strings.HasPrefix(tag, prefix+"-") {
			return "zh-TW"
		}
	}
	if tag == "zh" || strings.HasPrefix(tag, "zh-") {
		return "zh"
	}
	return "en"
}

// Locale returns the BCP 47 tag used by native framework controls.
func Locale(language string) string {
	switch Language(language) {
	case "zh":
		return "zh-CN"
	case "zh-TW":
		return "zh-TW"
	default:
		return "en"
	}
}

// Text resolves a dotted key and substitutes named {{parameters}} literally.
// Missing translations fall back to English, then the key itself.
func Text(language, key string, parameters map[string]string) string {
	lookup := func(language string) string {
		var value any = catalogs[language]
		for _, part := range strings.Split(key, ".") {
			object, ok := value.(map[string]any)
			if !ok {
				return ""
			}
			value = object[part]
		}
		text, _ := value.(string)
		return text
	}
	value := lookup(Language(language))
	if value == "" {
		value = lookup("en")
	}
	if value == "" {
		return key
	}
	var result strings.Builder
	for {
		start := strings.Index(value, "{{")
		if start < 0 {
			result.WriteString(value)
			return result.String()
		}
		end := strings.Index(value[start+2:], "}}")
		if end < 0 {
			result.WriteString(value)
			return result.String()
		}
		end += start + 2
		result.WriteString(value[:start])
		if replacement, ok := parameters[strings.TrimSpace(value[start+2:end])]; ok {
			result.WriteString(replacement)
		} else {
			result.WriteString(value[start : end+2])
		}
		value = value[end+2:]
	}
}
