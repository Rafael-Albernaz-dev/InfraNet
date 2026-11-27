package presentation

import (
	"context"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type fileFilter struct {
	DisplayName string
	Pattern     string
}

type saveDialogOptions struct {
	Title           string
	DefaultFilename string
	Filters         []fileFilter
}

type openDialogOptions struct {
	Title   string
	Filters []fileFilter
}

func wailsClipboardSetText(_ context.Context, text string) error {
	app := application.Get()
	if app == nil || !app.Clipboard.SetText(text) {
		return errors.New("clipboard unavailable")
	}
	return nil
}

func wailsSaveFileDialog(_ context.Context, opts saveDialogOptions) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("application unavailable")
	}
	dialog := app.Dialog.SaveFile().
		SetMessage(opts.Title).
		SetFilename(opts.DefaultFilename)
	if win := app.Window.Current(); win != nil {
		dialog.AttachToWindow(win)
	}
	for _, f := range opts.Filters {
		dialog.AddFilter(f.DisplayName, f.Pattern)
	}
	return dialog.PromptForSingleSelection()
}

func wailsOpenFileDialog(_ context.Context, opts openDialogOptions) (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("application unavailable")
	}
	dialog := app.Dialog.OpenFile().
		SetTitle(opts.Title)
	if win := app.Window.Current(); win != nil {
		dialog.AttachToWindow(win)
	}
	for _, f := range opts.Filters {
		dialog.AddFilter(f.DisplayName, f.Pattern)
	}
	return dialog.PromptForSingleSelection()
}
