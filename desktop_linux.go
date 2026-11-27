//go:build !windows

package main

import (
	"infradesktop/internal/adapters/presentation"
	"infradesktop/internal/composition"
)

func newDesktopApp() *presentation.App {
	return composition.Desktop()
}
