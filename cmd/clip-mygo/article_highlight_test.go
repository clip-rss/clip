package main

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestArticleQueryLiteralTokens(t *testing.T) {
	for _, tc := range []struct {
		text, query string
		want        []string
	}{
		{"Swift Concurrency", "swift", []string{"Swift"}},
		{"周刊 Swift 专题", "周刊 swift", []string{"周刊", "Swift"}},
		{"a (b) c.d", "(b) c.d", []string{"(b)", "c.d"}},
		{"RSS RSS", "RSS", []string{"RSS", "RSS"}},
		{"reading", "\uFEFF \t", nil},
		{"reading", "missing", nil},
	} {
		var got []string
		if pattern := articleQueryPattern(tc.query); pattern != nil {
			got = pattern.FindAllString(tc.text, -1)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%q/%q: matches=%q want=%q", tc.text, tc.query, got, tc.want)
		}
	}
}

func TestArticleHighlightPaintAndClearPreserveLineLimit(t *testing.T) {
	for _, name := range []string{"light", "dark"} {
		theme := shellTheme(name, false)
		query := ""
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(&theme)
			ui.Column(c).Fill().Background(theme.Surface).Children(func() {
				articleHighlightedText(c, "RSS reading and rss stories across multiple lines of text", articleQueryPattern(query)).Label("summary").FontSize(12).LineHeight(1.4).MaxLines(2)
			})
		}, 180, 100)
		plain := append([]byte(nil), tt.Image().Pix...)
		query = "rss"
		tt.Frame()
		bounds, ok := tt.Find("summary")
		if !ok || bounds.H > 34 || bounds.W > 180 || bytes.Equal(plain, tt.Image().Pix) {
			t.Fatalf("%s highlight missing or escapes two lines: %+v", name, bounds)
		}
		query = ""
		tt.Frame()
		if !bytes.Equal(plain, tt.Image().Pix) {
			t.Fatalf("%s clearing search leaves stale highlights", name)
		}
	}
}
