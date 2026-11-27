package main

import (
	"context"
	"embed"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"infradesktop/internal/adapters/presentation"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed packaging/linux/assets/infradesktop-512.png
var icon []byte

func main() {
	app := newDesktopApp()
	ctx, cancel := context.WithCancel(context.Background())
	presentation.AttachContext(app, ctx)
	wailsApp := application.New(application.Options{
		Name: "InfraNet",
		Icon: icon,
		Services: []application.Service{
			application.NewService(app),
		},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
		},
		Linux: application.LinuxOptions{
			ProgramName: "infradesktop",
		},
		OnShutdown: func() {
			cancel()
		},
	})
	manager := &windowManager{wailsApp: wailsApp, icon: icon}
	startDevMultiwindowTrigger(manager)
	keyBindings := map[string]func(application.Window){}
	if os.Getenv("INFRADESKTOP_DEV_MULTIWINDOW") == "1" {
		keyBindings["ctrl+shift+n"] = func(_ application.Window) {
			manager.openSecondaryWindow()
		}
	}
	mainWindow := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:        "main",
		Title:       "InfraNet",
		Width:       1440,
		Height:      860,
		MinWidth:    720,
		MinHeight:   600,
		KeyBindings: keyBindings,
		Linux: application.LinuxWindow{
			Icon: icon,
		},
	})
	manager.wireVisibility(mainWindow)
	mainWindow.OnWindowEvent(events.Common.WindowRuntimeReady, func(_ *application.WindowEvent) {
		fitWindowToScreen(wailsApp, mainWindow)
	})
	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if presentation.PreventClose(app) {
			e.Cancel()
			return
		}
		manager.closeAllSecondary()
	})
	if err := wailsApp.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "desktop initialization failed")
		os.Exit(1)
	}
}
