package catalog

import (
	"testing"
	"testing/fstest"

	nativei18n "github.com/egoist/mygo/i18n"
)

func TestNativeFrameworkOverridesShareCatalogs(t *testing.T) {
	RegisterNativeCatalog()
	RegisterNativeCatalog() // registration is safe to call for each appearance update
	library, err := nativei18n.NewLibraryCatalog(fstest.MapFS{
		"en.json": {Data: []byte(`{"divider":"Divider"}`)},
	}, "en", "mygo")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ locale, want string }{
		{"en", "Resize panes"}, {"zh-CN", "调整分栏宽度"}, {"zh-TW", "調整分欄寬度"},
	} {
		if got := library.Format(test.locale, "divider", nil); got != test.want {
			t.Errorf("framework divider in %s = %q, want %q", test.locale, got, test.want)
		}
	}
}

func TestBackendCatalogParityAndIndependentCopies(t *testing.T) {
	english := BackendMessages("en")
	if len(english) != 85 {
		t.Fatalf("backend migration lost messages: %d", len(english))
	}
	for _, language := range []string{"zh", "zh-TW"} {
		messages := BackendMessages(language)
		if len(messages) != len(english) {
			t.Fatalf("%s backend catalog key count differs", language)
		}
		for key := range english {
			if messages[key] == "" {
				t.Errorf("missing %s backend message %s", language, key)
			}
		}
	}
	english["feed.urlEmpty"] = "mutated copy"
	if BackendMessages("en")["feed.urlEmpty"] == "mutated copy" {
		t.Fatal("caller mutated shared message source")
	}
}

func TestLanguageAndLocale(t *testing.T) {
	for _, test := range []struct{ input, language, locale string }{
		{"zh", "zh", "zh-CN"}, {"zh_CN.UTF-8", "zh", "zh-CN"},
		{"zh-Hans-SG", "zh", "zh-CN"}, {"zh-Hant", "zh-TW", "zh-TW"},
		{"zh_HK", "zh-TW", "zh-TW"}, {"zh-TW", "zh-TW", "zh-TW"},
		{"en-US", "en", "en"}, {"", "en", "en"}, {"fr-FR", "en", "en"},
	} {
		if got := Language(test.input); got != test.language {
			t.Errorf("Language(%q) = %q", test.input, got)
		}
		if got := Locale(test.input); got != test.locale {
			t.Errorf("Locale(%q) = %q", test.input, got)
		}
	}
}

func TestSharedCatalogsAndLiteralParameters(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, key := range []string{"toolbar.addFeed", "toolbar.search.placeholder", "theme.system", "sidebar.allArticles", "settings.accessibility.liquidGlass", "settings.accessibility.liquidGlassDesc"} {
			if got := Text(language, key, nil); got == key || got == "" {
				t.Errorf("missing %s: %s", language, key)
			}
		}
	}
	if got := Text("en", "theme.ariaLabel", map[string]string{"label": "{{literal}}"}); got != "Current theme: {{literal}}, click to toggle" {
		t.Fatal(got)
	}
	if got := Text("en", "missing.key", nil); got != "missing.key" {
		t.Fatal(got)
	}
}
