//go:build gui && !linux && !darwin && !windows && !freebsd && !netbsd && !openbsd

package gui

import "github.com/gogpu/ui/widget"

func systemAccentSeed() widget.Color {
	return widget.Hex(0x6750A4)
}
