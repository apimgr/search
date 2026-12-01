//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly
// +build linux darwin freebsd openbsd netbsd dragonfly

package display

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Package-level function variables for testing
var (
	getGOOSFunc = func() string { return runtime.GOOS }
	launchctlManagerNameFunc = func() (string, error) {
		output, err := exec.Command("launchctl", "managername").Output()
		return string(output), err
	}
)

// detectPlatformDisplay detects display availability on Unix-like systems
func (e *DisplayEnv) detectPlatformDisplay() {
	switch getGOOSFunc() {
	case "darwin":
		e.detectMacOSDisplay()
	default:
		e.detectUnixDisplay()
	}
}

// detectMacOSDisplay detects display on macOS
func (e *DisplayEnv) detectMacOSDisplay() {
	// Remote sessions never use the local macOS display.
	if e.IsSSH || e.IsMosh {
		e.HasDisplay = false
		e.DisplayType = DisplayTypeNone
		return
	}

	if os.Getenv("__CFBundleIdentifier") != "" {
		e.HasDisplay = true
		e.DisplayType = DisplayTypeMacOS
		return
	}
	managerName, err := launchctlManagerNameFunc()
	if err == nil && strings.Contains(managerName, "Aqua") {
		e.HasDisplay = true
		e.DisplayType = DisplayTypeMacOS
		return
	}
	e.HasDisplay = false
	e.DisplayType = DisplayTypeNone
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
