package main

import (
	"context"

	"github.com/clip-rss/clip/api"
	"github.com/clip-rss/clip/internal/i18n"
	"github.com/clip-rss/clip/internal/notify"
	"github.com/egoist/mygo"
)

type nativePlatform struct {
	ctx    context.Context
	window *mygo.Window
	emit   func(string, any)
	badge  platformBadge
	// Injectable native operations let adapter contracts be tested without
	// opening dialogs or sending desktop notifications.
	save     func(mygo.SaveDialogOptions) (string, error)
	open     func(mygo.OpenDialogOptions) ([]string, error)
	openPath func(string) error
	send     func(context.Context, mygo.NotificationOptions) error
}

func (p *nativePlatform) platforms() api.ServicePlatforms {
	return api.ServicePlatforms{Settings: p, System: p, SaveOPML: p.saveOPML,
		Emit: p.Emit, Fonts: api.FontPlatform{Emit: p.Emit, OpenDirectory: p.OpenDirectory}}
}

func (p *nativePlatform) saveFile(options mygo.SaveDialogOptions) (string, error) {
	options.Parent = p.window
	if p.save != nil {
		return p.save(options)
	}
	return mygo.Dialog.Save(options)
}

func (p *nativePlatform) BackupDestination(language string) (string, error) {
	return p.saveFile(mygo.SaveDialogOptions{Title: i18n.T(language, "database.backup"), DefaultPath: "clip-backup.db", Filters: []mygo.FileFilter{{Name: i18n.T(language, "database.fileFilter"), Extensions: []string{"db"}}}})
}

func (p *nativePlatform) RestoreSource(language string) (string, error) {
	options := mygo.OpenDialogOptions{Parent: p.window, Title: i18n.T(language, "database.restore"), Filters: []mygo.FileFilter{{Name: i18n.T(language, "database.fileFilter"), Extensions: []string{"db"}}}}
	open := p.open
	if open == nil {
		open = mygo.Dialog.Open
	}
	paths, err := open(options)
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (p *nativePlatform) saveOPML(language string) (string, error) {
	return p.saveFile(mygo.SaveDialogOptions{Title: i18n.T(language, "opml.export"), DefaultPath: "clip-feeds.opml", Filters: []mygo.FileFilter{{Name: i18n.T(language, "opml.fileFilter"), Extensions: []string{"opml"}}}})
}

func (p *nativePlatform) openOPML(language string) (string, error) {
	options := mygo.OpenDialogOptions{Parent: p.window, Title: i18n.T(language, "opml.fileFilter"), Filters: []mygo.FileFilter{{Name: i18n.T(language, "opml.fileFilter"), Extensions: []string{"opml", "xml"}}}}
	open := p.open
	if open == nil {
		open = mygo.Dialog.Open
	}
	paths, err := open(options)
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (p *nativePlatform) SaveImage(language, filename string) (string, error) {
	return p.saveFile(mygo.SaveDialogOptions{Title: i18n.T(language, "image.save"), DefaultPath: filename, Filters: []mygo.FileFilter{{Name: i18n.T(language, "image.fileFilter"), Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "svg", "avif", "bmp"}}}})
}

func (p *nativePlatform) Emit(name string, payload any) {
	if p.emit != nil {
		p.emit(name, payload)
	}
}

func (p *nativePlatform) OpenDirectory(path string) error {
	if p.openPath != nil {
		return p.openPath(path)
	}
	return mygo.Shell.OpenPath(path)
}

func (p *nativePlatform) Send(message notify.Message) error {
	options := mygo.NotificationOptions{ID: message.ID, Title: message.Title, Body: message.Body}
	if p.send != nil {
		return p.send(p.ctx, options)
	}
	return mygo.NewNotification(options).ShowContext(p.ctx)
}
