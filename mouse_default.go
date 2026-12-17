//go:build !linux || !gtk3 || !cgo

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func wireMouse(*application.WebviewWindow) {}
