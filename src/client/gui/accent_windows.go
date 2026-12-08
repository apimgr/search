//go:build gui && windows

package gui

import (
	"os/exec"
	"regexp"

	"github.com/gogpu/ui/widget"
)

var windowsAccentValue = regexp.MustCompile(`(?i)0x[0-9a-f]{8}`)

func systemAccentSeed() widget.Color {
	output, err := exec.Command("reg", "query", `HKCU\Software\Microsoft\Windows\DWM`, "/v", "ColorizationColor").Output()
	if err == nil {
		if value := windowsAccentValue.Find(output); value != nil {
			if color, ok := parseWindowsAccent(string(value)); ok {
				return color
			}
		}
	}
	return widget.Hex(0x0078D4)
}
