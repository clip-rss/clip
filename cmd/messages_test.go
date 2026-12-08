package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"

	i18n "github.com/clip-rss/clip/internal/i18n/catalog"
)

func TestNativeMessageReferencesExist(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".go") || strings.HasSuffix(file.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			index := 0
			switch selector.Sel.Name {
			case "text", "showMessage":
			case "settingsItem", "settingsChoice", "settingsToggle":
				index = 2
			case "Text":
				name, ok := selector.X.(*ast.Ident)
				if !ok || name.Name != "i18n" {
					return true
				}
				index = 1
			default:
				return true
			}
			if len(call.Args) <= index {
				return true
			}
			literal, ok := call.Args[index].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			key, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatal(err)
			}
			if key == "" && index == 2 {
				return true // Settings items may omit their help text.
			}
			for _, language := range []string{"zh", "zh-TW", "en"} {
				message := i18n.Text(language, key, nil)
				if message == key || strings.Trim(message, "?") == "" {
					t.Errorf("%s references missing %s message %q", file.Name(), language, key)
				}
			}
			return true
		})
	}
}

func TestFeedbackRetranslatesWithoutRepeatingRequest(t *testing.T) {
	view := &runtimeView{}
	view.settings.Language = "en"
	view.showMessage("article.searchResult", map[string]string{"count": "12"})
	if got := view.statusText(); got != "12 articles found" {
		t.Fatal(got)
	}
	view.settings.Language = "zh"
	if got := view.statusText(); got != i18n.Text("zh", "article.searchResult", map[string]string{"count": "12"}) {
		t.Fatal(got)
	}
	view.status = "fixture failure"
	if got := view.statusText(); got != "fixture failure" {
		t.Fatal(got)
	}
}

func TestDynamicNativeMessageReferencesExist(t *testing.T) {
	groups := map[string][]string{
		"theme.":                  {"system", "light", "dark"},
		"reader.background.":      {"default", "light", "dark"},
		"article.filter.":         {"all", "unread", "starred"},
		"settings.backup.webdav.": {"urlDesc", "passwordDesc"},
	}
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for prefix, suffixes := range groups {
			for _, suffix := range suffixes {
				key := prefix + suffix
				if got := i18n.Text(language, key, nil); got == "" || got == key {
					t.Errorf("missing dynamic %s message %q", language, key)
				}
			}
		}
	}
}
