//go:build windows

package main

import "infradesktop/internal/adapters/presentation"

func newDesktopApp() *presentation.App {
	return presentation.NewWindowsStub()
}

func startDevMultiwindowTrigger(_ *windowManager) {}
