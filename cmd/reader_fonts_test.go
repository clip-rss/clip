package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/clip-rss/clip/internal/fonts"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font/gofont/goregular"
)

func TestReaderManyInstalledFontsKeepPopoverControlsVisible(t *testing.T) {
	for _, language := range []string{"zh", "zh-TW", "en"} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(language+"/"+theme, func(t *testing.T) {
				v := &runtimeView{settings: store.DefaultSettings(), selected: &store.Item{ID: 1, Content: "<p>Body</p>"}}
				v.settings.Language, v.settings.Theme = language, theme
				for i := range 20 {
					v.readerFonts = append(v.readerFonts, readerFont{id: fmt.Sprintf("installed-%d", i), family: "Segoe UI"})
				}
				tt := ui.NewTester(v.readerPane, 360, 600)
				if err := tt.Click(v.text("reader.settings.title")); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				for _, label := range []string{v.text("reader.settings.lineHeight"), v.text("reader.settings.chooseFont"), v.text("reader.settings.background")} {
					r, ok := tt.Find(label)
					if !ok || r.Y < 0 || r.Y+r.H > 600 {
						t.Fatalf("font list displaced %s: %+v", label, r)
					}
				}
				for _, key := range []string{"reader.lineHeight.compact", "reader.lineHeight.moderate", "reader.lineHeight.loose", "reader.width.narrow", "reader.width.wide", "reader.width.full", "reader.background.default", "reader.background.light", "reader.background.dark"} {
					option, ok := tt.AccessByRole(ui.RoleRadio, v.text(key))
					if !ok || option.Bounds.X < 0 || option.Bounds.X+option.Bounds.W > 360.5 || option.Bounds.Y+option.Bounds.H > 600.5 {
						t.Fatalf("segmented option clipped in narrow reader: %s %+v", key, option)
					}
				}
				capture := func(name string) {
					directory := os.Getenv("CLIP_NATIVE_READER_IMAGES")
					if directory == "" {
						return
					}
					tt.Advance(200 * time.Millisecond)
					if err := os.MkdirAll(directory, 0755); err != nil {
						t.Fatal(err)
					}
					file, err := os.Create(filepath.Join(directory, fmt.Sprintf("reading-settings-%s-%s-%s.png", language, theme, name)))
					if err != nil {
						t.Fatal(err)
					}
					encodeErr, closeErr := png.Encode(file, tt.Image()), file.Close()
					if encodeErr != nil || closeErr != nil {
						t.Fatal(encodeErr, closeErr)
					}
				}
				capture("panel")
				if tt.HasText(v.text("reader.settings.fontNew")) {
					t.Fatal("more fonts should be inside the font menu")
				}
				if err := tt.Click(v.text("reader.settings.chooseFont")); err != nil {
					t.Fatal(err)
				}
				if more, ok := tt.AccessByRole(ui.RoleMenuItem, v.text("reader.settings.fontNew")); !ok || !more.Disabled {
					t.Fatal("font menu is missing its disabled library entry")
				}
				capture("font-menu")
				tt.Key(0, ui.KeyEscape)
				if !v.typographyOpen || !tt.Focused(v.text("reader.settings.chooseFont")) {
					t.Fatal("font menu dismissal closed the reading settings or lost focus")
				}
			})
		}
	}
}

// 已下载字体在设置下拉与阅读字号弹层里用清单显示名，而不是内部族别名
// （Clip Reader <id>）或原始 id；没有 sidecar 的旧安装回退到 id。
func TestInstalledFontLabelsUseRecordedDisplayName(t *testing.T) {
	v := &runtimeView{settings: store.DefaultSettings()}
	v.settings.Language = "zh"
	v.readerFonts = []readerFont{
		{id: "lxgw-wenkai", family: "Clip Reader lxgw-wenkai", name: "霞鹜文楷"},
		{id: "old-font", family: "Clip Reader old-font"},
	}
	if got := v.settingsFontLabel("lxgw-wenkai"); got != "霞鹜文楷" {
		t.Fatalf("settings label = %q, want catalog display name", got)
	}
	if got := v.settingsFontLabel("old-font"); got != "old-font" {
		t.Fatalf("settings label fallback = %q, want id", got)
	}
	tt := ui.NewTester(func(c *ui.Context) { v.readerFontMenu(c) }, 360, 240)
	if err := tt.Click(v.text("reader.settings.chooseFont")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, "霞鹜文楷"); !ok {
		t.Fatal("reader font menu does not show the catalog display name")
	}
	if _, ok := tt.AccessByRole(ui.RoleMenuItemCheckBox, "lxgw-wenkai"); ok {
		t.Fatal("reader font menu still exposes the raw id")
	}
}

func TestReaderInstalledFontAppliesPreviewsFallsBackAndDeletes(t *testing.T) {
	v, next := actionFixture(t)
	v.selectArticle(v.items[0].ID)
	next()
	v.fontDirectory = filepath.Join(filepath.Dir(v.services.Store.Path()), "fonts")
	dir := filepath.Join(v.fontDirectory, "reader-test")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Regular.ttf"), goregular.TTF, 0644); err != nil {
		t.Fatal(err)
	}
	if err := fonts.WriteInfo(v.fontDirectory, "reader-test", "Reader Test Font"); err != nil {
		t.Fatal(err)
	}
	v.reloadReaderFonts()
	if len(v.readerFonts) != 1 || v.fontError != "" {
		t.Fatalf("fonts=%+v error=%s", v.readerFonts, v.fontError)
	}
	if v.readerFonts[0].displayName() != "Reader Test Font" {
		t.Fatalf("installed font display name = %q", v.readerFonts[0].displayName())
	}
	v.chooseReaderFont("reader-test")
	_, _, _, family := v.readerTypography()
	if family != "Clip Reader reader-test" {
		t.Fatalf("font family=%s", family)
	}
	registered := false
	for _, face := range ui.FontFamilies() {
		if face.Name == family && face.Registered {
			registered = true
		}
	}
	if !registered {
		t.Fatal("reader alias was not registered with the renderer")
	}
	tt := ui.NewTester(v.installedFontControls, 600, 400)
	if !tt.HasText("中文閱讀 · 阅读，让思想流动。The quick brown fox 0123456789") {
		t.Fatal("font preview missing")
	}
	if err := tt.Click(v.text("native.fontDelete")); err != nil {
		t.Fatal(err)
	}
	if len(v.readerFonts) != 0 || v.readerFontFamily("reader-test") != "Segoe UI" {
		t.Fatal("deleted face still selectable")
	}
	installed, err := fonts.List(v.fontDirectory)
	if err != nil || len(installed) != 0 {
		t.Fatalf("font files retained: %+v %v", installed, err)
	}
	saved, err := v.services.Store.GetSettings()
	if err != nil || saved.ReaderFontFamily != "sans" {
		t.Fatalf("deleted selection persisted: %+v %v", saved, err)
	}
}
