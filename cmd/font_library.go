package main

import (
	"bytes"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/fonts"
	"github.com/clip-rss/clip/internal/logging"
	"github.com/egoist/mygo/ui"
)

func (v *runtimeView) fontLibraryControls(c *ui.Context) {
	ui.Column(c.Key("font-library")).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Row(c.Key("font-actions")).FillWidth().Shrink(0).Padding(20, 24, 12).Children(func() {
			v.fontActionButton(c, v.text("settings.fonts.refresh"), v.fontLoading && v.fontDownloadID == "").Disabled(v.fontLoading).OnClick(v.loadFontCatalog)
		})
		ui.Scroll(c.Key("font-list")).FillWidth().Grow(1).MinHeight(0).Label(v.text("settings.fonts.title")).Children(func() {
			ui.Column(c).FillWidth().Padding(0, 24).Gap(12).Children(func() { v.fontListControls(c) })
		})
		ui.Row(c.Key("font-feedback-link")).FillWidth().Shrink(0).Padding(12, 24, 20).Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Text(c, v.text("settings.fonts.missingFontHint"))
			v.fontLink(c, v.text("settings.fonts.missingFontLink"), "https://github.com/clip-rss/clip-font/issues")
		})
	})
}

func (v *runtimeView) fontListControls(c *ui.Context) {
	var installed []fonts.Installed
	if v.services != nil {
		local, err := v.services.Business.Fonts.ListInstalledFonts()
		if err != nil {
			ui.Text(c, err.Error()).Wrap().Role(ui.RoleAlert)
		}
		for _, font := range local {
			if len(font.Files) > 0 && !(v.fontLoading && v.fontDownloadID == font.ID) {
				installed = append(installed, font)
			}
		}
	}
	downloaded := make(map[string]bool, len(installed))
	for _, font := range installed {
		downloaded[font.ID] = true
	}
	var available []api.FontDef
	for _, font := range v.fonts {
		if !downloaded[font.ID] {
			available = append(available, font)
		}
	}
	v.fontSection(c.Key("downloaded"), "settings.fonts.downloaded", len(installed), func(c *ui.Context) {
		v.installedFontCards(c, installed)
		if len(installed) == 0 {
			ui.Text(c, v.text("settings.fonts.downloadedEmpty")).Wrap().TextColor(c.Theme().TextMuted)
		}
	})
	v.fontSection(c.Key("not-downloaded"), "settings.fonts.notDownloaded", len(available), func(c *ui.Context) {
		for _, font := range available {
			v.catalogFontControls(c, font)
		}
		if len(available) == 0 && !v.fontLoading {
			ui.Text(c, v.text("settings.fonts.notDownloadedEmpty")).Wrap().TextColor(c.Theme().TextMuted)
		}
	})
}

func (v *runtimeView) fontSection(c *ui.Context, key string, count int, content func(*ui.Context)) {
	ui.Column(c).FillWidth().Gap(12).Role(ui.RoleGroup).Label(v.text(key)).Children(func() {
		ui.Row(c.Key("heading")).FillWidth().AlignItems(ui.Center).Gap(8).Padding(8, 0).Children(func() {
			ui.Text(c, v.text(key)).FontSize(16).Bold().Role(ui.RoleHeading)
			ui.Text(c, strconv.Itoa(count)).TextColor(c.Theme().TextMuted)
		})
		content(c)
	})
}

func (v *runtimeView) catalogFontControls(c *ui.Context, font api.FontDef) {
	ui.Column(c.Key("catalog/"+font.ID)).FillWidth().Padding(12).Gap(8).Border(1, c.Theme().Border).Radius(8).Children(func() {
		ui.Text(c, font.Name).FontSize(16).Bold()
		ui.Text(c, fontFilesSummary(font.Files)).Wrap().TextColor(c.Theme().TextMuted)
		ui.Row(c).Wrap().Gap(8).Children(func() {
			if font.LicenseFile != "" {
				v.fontLink(c, font.License, "https://github.com/clip-rss/clip-font/blob/main/"+font.LicenseFile).AlignSelf(ui.Center)
			} else {
				ui.Text(c, font.License)
			}
			if font.Preview != "" {
				v.fontActionButton(c.Key("preview"), v.text("settings.fonts.preview"), v.fontPreviewBusy && v.fontPreviewID == font.ID).Disabled(v.fontPreviewBusy).OnClick(func() { v.loadFontPreview(font.ID) })
			}
			label := v.text("settings.fonts.download")
			downloading := v.fontLoading && v.fontDownloadID == font.ID
			if downloading && v.fontDownloadTotal > 0 {
				percent := min(100, int(100*float64(v.fontDownloaded)/float64(v.fontDownloadTotal)))
				label = feedbackMessage{key: "settings.fonts.downloading", parameters: map[string]string{"percent": strconv.Itoa(percent)}}.text(v.settings.Language)
			}
			v.fontActionButton(c.Key("download"), label, downloading).Disabled(v.fontLoading).OnClick(func() { v.installLibraryFont(font) })
		})
	})
}

func fontFilesSummary(files []api.FontFile) string {
	var total int64
	var formats []string
	for _, file := range files {
		total += file.Size
		format := strings.ToUpper(strings.TrimSpace(file.Format))
		if format != "" && !slices.Contains(formats, format) {
			formats = append(formats, format)
		}
	}
	parts := []string{fmt.Sprintf("%.1f MiB", float64(total)/(1024*1024))}
	if len(formats) > 0 {
		parts = append(parts, strings.Join(formats, " / "))
	}
	return strings.Join(parts, " · ")
}

// fontActionButton draws a font library button: glass when the appearance
// preference allows it, matching the settings window's controls, and the
// theme's regular button otherwise.
func (v *runtimeView) fontActionButton(c *ui.Context, label string, loading bool) ui.Element {
	var button ui.Element
	if v.settingsGlass(c) {
		button = v.shellGlassButton(c, label)
	} else {
		button = shellButton(c, label)
	}
	button = button.Busy(loading)
	if loading {
		button.Row().Gap(6).AlignItems(ui.Center).Children(func() {
			v.loadingIndicator(c).Size(14, 14).Shrink(0)
		})
	}
	return button
}

func (v *runtimeView) fontLink(c *ui.Context, label, url string) ui.Element {
	return ui.Link(c, label, "").Tooltip(url).OnClick(func() {
		c.OpenURLThen(url, func(err error) {
			if err != nil {
				v.fontError = err.Error()
				v.fontFeedbackRevision++
			}
		})
	})
}

func (v *runtimeView) renderFontFeedback(c *ui.Context) {
	message, kind := v.fontStatusText(), "success"
	if v.fontLoading {
		message = ""
	} else if v.fontError != "" {
		kind = "error"
	} else if v.fontFeedback.key == "native.fontCanceled" || v.fontFeedback.key == "native.fontCount" {
		// The catalog size is information, not a success or a failure.
		kind = "info"
	}
	v.fontToast.render(c, "font-feedback", message, kind, v.fontFeedbackRevision, 0)
	message = ""
	if v.fontPreviewError != "" {
		message = v.text("settings.fonts.previewFailed")
	}
	v.fontPreviewToast.render(c, "font-preview-error", message, "error", v.fontPreviewRevision, 0)
	v.renderToastViewport(c)
}

func (v *runtimeView) fontPreviewFields(c *ui.Context) {
	if v.fontPreview != nil {
		ui.Image(c, v.fontPreview).FillWidth().Grow(1).MinHeight(0).Fit(ui.Contain).Label(v.fontPreviewImageID)
	}
}

func (v *runtimeView) closeFontLibrary() {
	if v.requests != nil {
		v.requests.CancelFont()
		v.requests.CancelFontPreview()
	}
	v.fontLoading, v.fontDownloadID = false, ""
	v.fontPreview, v.fontPreviewID, v.fontPreviewImageID, v.fontPreviewBusy, v.fontPreviewError = nil, "", "", false, ""
	v.fontError, v.fontFeedback = "", feedbackMessage{}
	v.fontFeedbackRevision++
	v.fontPreviewRevision++
}

func (v *runtimeView) initializeFontLibrary() {
	v.reloadReaderFonts()
	v.loadFontCatalog()
}

func (v *runtimeView) loadFontCatalog() {
	if v.fontLoading || v.requests == nil {
		return
	}
	v.fontLoading, v.fontDownloadID = true, ""
	v.fontError, v.fontFeedback = "", feedbackMessage{}
	v.fontFeedbackRevision++
	v.requests.FontCatalog(func(catalog *api.FontCatalog, err error) {
		v.fontLoading = false
		if err != nil {
			v.fontError = err.Error()
			return
		}
		v.fonts = catalog.Fonts
		v.showFontMessage("native.fontCount", map[string]string{"count": strconv.Itoa(len(v.fonts))})
	})
}

func (v *runtimeView) installLibraryFont(font api.FontDef) {
	if v.fontLoading || v.requests == nil {
		return
	}
	v.fontLoading, v.fontDownloadID, v.fontDownloaded, v.fontDownloadTotal = true, font.ID, 0, 0
	logging.Printf("fonts", "download started")
	v.fontError, v.fontFeedback = "", feedbackMessage{}
	v.fontFeedbackRevision++
	v.requests.DownloadFont(font.ID, func(err error) {
		v.fontLoading, v.fontDownloadID = false, ""
		if err != nil {
			v.fontError = err.Error()
			logging.Warnf("fonts", "download failed")
			return
		}
		v.reloadReaderFonts()
		logging.Printf("fonts", "download completed")
		if v.fontError == "" {
			v.showFontMessage("native.installedFont", map[string]string{"name": font.Name})
		}
	})
}

func (v *runtimeView) loadFontPreview(id string) {
	if v.requests == nil || v.fontPreviewBusy {
		return
	}
	v.fontPreviewID, v.fontPreviewError, v.fontPreviewBusy = id, "", true
	v.fontPreviewRevision++
	if v.fontFeedback.key == "native.fontCount" {
		v.fontFeedback = feedbackMessage{}
	}
	v.requests.FontPreview(id, func(data []byte, err error) {
		v.fontPreviewBusy = false
		if err == nil {
			cfg, _, decodeErr := image.DecodeConfig(bytes.NewReader(data))
			if decodeErr != nil {
				err = decodeErr
			} else if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
				err = fmt.Errorf("font preview exceeds image budget")
			}
		}
		var preview ui.ImageSource
		if err == nil {
			preview, err = ui.DecodeImage(data)
		}
		if err != nil {
			v.fontPreviewError = err.Error()
			return
		}
		v.fontPreview, v.fontPreviewImageID = preview, id
		if v.showFontPreviewWindow != nil {
			v.showFontPreviewWindow()
		}
	})
}
