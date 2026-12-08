//go:build gui && !freebsd && !netbsd && !openbsd

package gui

import (
	"testing"

	"github.com/gogpu/ui/widget"
)

func TestParseSystemAccentValues(t *testing.T) {
	if got, ok := parseLinuxAccent("'purple'"); !ok || got != (systemAccentTestColor(0x9141AC)) {
		t.Fatalf("parseLinuxAccent() = (%v, %t), want GNOME purple", got, ok)
	}
	if got, ok := parseMacOSAccent("4"); !ok || got != (systemAccentTestColor(0x007AFF)) {
		t.Fatalf("parseMacOSAccent() = (%v, %t), want macOS blue", got, ok)
	}
	if got, ok := parseWindowsAccent("0xffd77800"); !ok || got != (systemAccentTestColor(0xD77800)) {
		t.Fatalf("parseWindowsAccent() = (%v, %t), want decoded registry accent", got, ok)
	}
}

func systemAccentTestColor(hex uint32) widget.Color {
	return widget.Hex(hex)
}
