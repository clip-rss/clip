package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/fonts"
	"github.com/clip-rss/clip/internal/store"
	"github.com/egoist/mygo/ui"
)

type readerFont struct{ id, family, name string }

// displayName is the label for menus and labels. name is the catalog display
// name recorded in the install sidecar; older installs without one fall back
// to the id rather than exposing the internal registered alias (family).
func (f readerFont) displayName() string {
	if f.name != "" {
		return f.name
	}
	return f.id
}

// MyGo retains registered faces for the application lifetime. Avoid registering
// identical bytes again when the library opens or a download completes.
var registeredReaderFonts = struct {
	sync.Mutex
	faces map[string][32]byte
}{faces: map[string][32]byte{}}

func readReaderFonts(root string) ([]readerFont, error) {
	installed, err := fonts.List(root)
	if err != nil {
		return nil, err
	}
	var out []readerFont
	var failures []string
	for _, item := range installed {
		family := "Clip Reader " + item.ID
		valid := false
		for _, file := range item.Files {
			if !slices.Contains([]string{".ttf", ".otf", ".ttc", ".otc"}, strings.ToLower(filepath.Ext(file.Name))) {
				continue
			}
			path, err := fonts.ServeAssetPath(root, item.ID, file.Name)
			if err != nil {
				failures = append(failures, err.Error())
				continue
			}
			data, err := os.ReadFile(path)
			if err == nil {
				digest := sha256.Sum256(data)
				registeredReaderFonts.Lock()
				if registeredReaderFonts.faces[path] != digest {
					err = ui.RegisterFont(data, family)
					if err == nil {
						registeredReaderFonts.faces[path] = digest
					}
				}
				registeredReaderFonts.Unlock()
			}
			if err != nil {
				failures = append(failures, fmt.Sprintf("%s: %v", file.Name, err))
				continue
			}
			valid = true
		}
		if valid {
			out = append(out, readerFont{id: item.ID, family: family, name: item.Name})
		}
	}
	if len(failures) > 0 {
		return out, fmt.Errorf("%s", strings.Join(failures, "; "))
	}
	return out, nil
}

func (v *runtimeView) reloadReaderFonts() {
	if v.fontDirectory == "" {
		return
	}
	fonts, err := readReaderFonts(v.fontDirectory)
	v.readerFonts = fonts
	v.fontError = ""
	if err != nil {
		v.fontError = err.Error()
	}
	v.readerReflow = true
}

func (v *runtimeView) readerFontFamily(id string) string {
	switch id {
	case "serif":
		return "Georgia"
	case "mono":
		return "Consolas"
	}
	for _, f := range v.readerFonts {
		if f.id == id {
			return f.family
		}
	}
	return "Segoe UI"
}

func (v *runtimeView) chooseReaderFont(id string) {
	v.changeReaderSettings(func(s *store.Settings) {
		if v.interactions.focusMode {
			s.FocusFontFamily = id
		} else {
			s.ReaderFontFamily = id
		}
	})
}

func (v *runtimeView) installedFontControls(c *ui.Context) {
	if v.services == nil {
		return
	}
	installed, err := v.services.Business.Fonts.ListInstalledFonts()
	if err != nil {
		ui.Text(c, err.Error()).Wrap().Role(ui.RoleAlert)
	}
	v.installedFontCards(c, installed)
}

func (v *runtimeView) installedFontCards(c *ui.Context, installed []fonts.Installed) {
	for _, local := range installed {
		font := readerFont{id: local.ID}
		for _, registered := range v.readerFonts {
			if registered.id == local.ID {
				font = registered
				break
			}
		}
		catalog := api.FontDef{ID: font.id, Name: font.displayName()}
		for _, entry := range v.fonts {
			if entry.ID == font.id {
				catalog = entry
				break
			}
		}
		ui.Column(c.Key("installed/"+font.id)).FillWidth().Gap(8).Padding(12).Border(1, c.Theme().Border).Radius(8).Children(func() {
			ui.Text(c, catalog.Name).FontSize(16).Bold()
			var files []api.FontFile
			for _, file := range local.Files {
				files = append(files, api.FontFile{Size: file.Size, Format: strings.TrimPrefix(filepath.Ext(file.Name), ".")})
			}
			ui.Text(c, fontFilesSummary(files)).Wrap().TextColor(c.Theme().TextMuted)
			if font.family != "" {
				ui.Text(c, "中文閱讀 · 阅读，让思想流动。The quick brown fox 0123456789").Font(font.family).FontSize(20).Wrap()
			} else {
				ui.Text(c, v.text("settings.fonts.previewFailed")).Role(ui.RoleAlert)
			}
			ui.Row(c).Wrap().Gap(8).Children(func() {
				if catalog.LicenseFile != "" {
					v.fontLink(c, catalog.License, "https://github.com/clip-rss/clip-font/blob/main/"+catalog.LicenseFile).AlignSelf(ui.Center)
				}
				if catalog.Preview != "" {
					v.fontActionButton(c.Key("preview"), v.text("settings.fonts.preview"), v.fontPreviewBusy && v.fontPreviewID == font.id).Disabled(v.fontPreviewBusy).OnClick(func() { v.loadFontPreview(font.id) })
				}
				v.settingsButton(c, v.text("native.fontApply")).Disabled(font.family == "").OnClick(func() { v.chooseReaderFont(font.id) })
				v.settingsButton(c, v.text("settings.fonts.openDir")).OnClick(func() {
					if err := v.services.Business.Fonts.OpenFontDirectory(font.id); err != nil {
						v.fontError = err.Error()
					}
				})
				v.settingsButton(c, v.text("native.fontDelete")).Disabled(v.fontLoading).OnClick(func() {
					if err := v.services.Business.Fonts.DeleteFont(font.id); err != nil {
						v.fontError = err.Error()
						return
					}
					v.reloadReaderFonts()
					v.updateAppearance(func(s *store.Settings) {
						if s.ReaderFontFamily == font.id {
							s.ReaderFontFamily = "sans"
						}
						if s.FocusFontFamily == font.id {
							s.FocusFontFamily = "sans"
						}
					})
				})
			})
		})
	}
}
