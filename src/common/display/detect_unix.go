//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly
// +build linux darwin freebsd openbsd netbsd dragonfly

package display

import (
	"os"
	"runtime"
)

var getGOOSFunc = func() string { return runtime.GOOS }

// detectPlatformDisplay detects display availability on Unix-like systems
func (e *DisplayEnv) detectPlatformDisplay() {
	switch getGOOSFunc() {
	case "darwin":
		e.detectMacOSDisplay()
	default:
		e.detectUnixDisplay()
	}
}

// detectUnixDisplay detects display on Linux/BSD systems
func (e *DisplayEnv) detectUnixDisplay() {
	// Check for Wayland first (preferred over X11)
	if waylandDisplay := os.Getenv("WAYLAND_DISPLAY"); waylandDisplay != "" {
		e.HasDisplay = true
		e.DisplayType = DisplayTypeWayland
		return
	}

	// Check for X11
	if xDisplay := os.Getenv("DISPLAY"); xDisplay != "" {
		e.HasDisplay = true
		e.DisplayType = DisplayTypeX11
		return
	}

	// No display available
	e.HasDisplay = false
	e.DisplayType = DisplayTypeNone
}
