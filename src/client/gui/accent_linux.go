//go:build gui && linux

package gui

import (
	"os/exec"

	"github.com/gogpu/ui/widget"
)

func systemAccentSeed() widget.Color {
	output, err := exec.Command("gsettings", "get", "org.gnome.desktop.interface", "accent-color").Output()
	if err == nil {
		if color, ok := parseLinuxAccent(string(output)); ok {
			return color
		}
	}
	return widget.Hex(0x3584E4)
}
