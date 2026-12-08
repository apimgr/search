//go:build gui && !freebsd && !netbsd && !openbsd

package gui

import (
	"strconv"
	"strings"

	"github.com/gogpu/ui/widget"
)

func parseLinuxAccent(value string) (widget.Color, bool) {
	var colors = map[string]widget.Color{
		"blue":   widget.Hex(0x3584E4),
		"teal":   widget.Hex(0x2190A4),
		"green":  widget.Hex(0x3A944A),
		"yellow": widget.Hex(0xC88800),
		"orange": widget.Hex(0xED5B00),
		"red":    widget.Hex(0xE62D42),
		"pink":   widget.Hex(0xD56199),
		"purple": widget.Hex(0x9141AC),
		"slate":  widget.Hex(0x6F8396),
	}
	name := strings.Trim(strings.TrimSpace(value), "'\"")
	color, ok := colors[strings.ToLower(name)]
	return color, ok
}

func parseMacOSAccent(value string) (widget.Color, bool) {
	index, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return widget.Color{}, false
	}
	colors := map[int]widget.Color{
		0: widget.Hex(0xFF3B30),
		1: widget.Hex(0xFF9500),
		2: widget.Hex(0xFFCC00),
		3: widget.Hex(0x34C759),
		4: widget.Hex(0x007AFF),
		5: widget.Hex(0xAF52DE),
		6: widget.Hex(0xFF2D55),
	}
	color, ok := colors[index]
	if index == -1 {
		return widget.Hex(0x007AFF), true
	}
	return color, ok
}

func parseWindowsAccent(value string) (widget.Color, bool) {
	value = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(value)), "0x"))
	if len(value) != 8 {
		return widget.Color{}, false
	}
	argb, err := strconv.ParseUint(value, 16, 32)
	if err != nil {
		return widget.Color{}, false
	}
	return widget.RGB8(uint8(argb>>16), uint8(argb>>8), uint8(argb)), true
}
