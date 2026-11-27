//go:build !windows

package main

import (
	"os"
	"os/signal"
	"syscall"

	"infradesktop/internal/adapters/presentation"
	"infradesktop/internal/composition"
)

func newDesktopApp() *presentation.App {
	return composition.Desktop()
}

func startDevMultiwindowTrigger(manager *windowManager) {
	if os.Getenv("INFRADESKTOP_DEV_MULTIWINDOW") != "1" {
		return
	}
	ch := make(chan os.Signal, 4)
	signal.Notify(ch, syscall.SIGUSR2)
	go func() {
		for range ch {
			manager.openSecondaryWindow()
		}
	}()
}
