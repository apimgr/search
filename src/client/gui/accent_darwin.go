//go:build gui && darwin

package gui

import (
	"os/exec"

	"github.com/gogpu/ui/widget"
)

func systemAccentSeed() widget.Color {
	output, err := exec.Command("defaults", "read", "-g", "AppleAccentColor").Output()
	if err == nil {
		if color, ok := parseMacOSAccent(string(output)); ok {
			return color
		}
	}
	return widget.Hex(0x007AFF)
}
