//go:build gui && !freebsd && !netbsd && !openbsd

package gui

import "github.com/gogpu/ui/primitives"

type guiLayout struct {
	mode      string
	columns   int
	sidebar   bool
	sidebarW  int
	fontScale float64
	minWidth  int
	minHeight int
}

func calculateGUILayout(width, height int, dpi float64) guiLayout {
	if dpi <= 0 {
		dpi = 96
	}
	scale := dpi / 96
	layout := guiLayout{mode: "mobile", columns: 1, fontScale: scale}
	switch {
	case width >= 3840:
		layout.mode, layout.columns, layout.sidebar, layout.sidebarW = "dashboard", 4, true, int(300*scale)
	case width >= 2560:
		layout.mode, layout.columns, layout.sidebar, layout.sidebarW = "wide", 3, true, int(280*scale)
	case width >= 1920:
		layout.mode, layout.columns, layout.sidebar, layout.sidebarW = "standard", 2, true, int(250*scale)
	case width >= 1280:
		layout.mode, layout.sidebar, layout.sidebarW = "compact", true, int(200*scale)
	}
	layout.minWidth = int(800 * scale)
	layout.minHeight = int(600 * scale)
	return layout
}

func (layout guiLayout) workspaceDirection() primitives.Direction {
	if layout.columns >= 2 {
		return primitives.DirectionHorizontal
	}
	return primitives.DirectionVertical
}

func (layout guiLayout) contentDirection() primitives.Direction {
	if layout.columns >= 3 {
		return primitives.DirectionHorizontal
	}
	return primitives.DirectionVertical
}

func (layout guiLayout) commandDirection() primitives.Direction {
	if layout.columns >= 4 {
		return primitives.DirectionHorizontal
	}
	return primitives.DirectionVertical
}

func (layout guiLayout) paneCount() int {
	commandPanes := 1
	if layout.commandDirection() == primitives.DirectionHorizontal {
		commandPanes = 2
	}
	contentPanes := commandPanes
	if layout.contentDirection() == primitives.DirectionHorizontal {
		contentPanes++
	}
	if layout.workspaceDirection() == primitives.DirectionHorizontal {
		contentPanes++
	}
	return contentPanes
}
