// Package display provides display environment detection for all binaries
// Per AI.md PART 7: BINARY REQUIREMENTS - Display Environment Detection
package display

// DisplayMode represents the interface selected for the current process.
type DisplayMode int

const (
	// DisplayModeHeadless means no display or interactive terminal is available.
	DisplayModeHeadless DisplayMode = iota
	// DisplayModeCLI means a command or piped output is being used.
	DisplayModeCLI
	// DisplayModeTUI means an interactive terminal is available.
	DisplayModeTUI
	// DisplayModeGUI means a native graphical display is available.
	DisplayModeGUI
)

// String returns the string representation of the mode
func (displayMode DisplayMode) String() string {
	switch displayMode {
	case DisplayModeHeadless:
		return "headless"
	case DisplayModeCLI:
		return "cli"
	case DisplayModeTUI:
		return "tui"
	case DisplayModeGUI:
		return "gui"
	default:
		return "unknown"
	}
}

// SupportsInteraction returns true if the mode supports user interaction
func (displayMode DisplayMode) SupportsInteraction() bool {
	return displayMode >= DisplayModeTUI
}

// SupportsColors returns true if the mode supports colored output
func (displayMode DisplayMode) SupportsColors() bool {
	return displayMode >= DisplayModeCLI
}

// SupportsRichOutput returns true if the mode supports rich formatted output
func (displayMode DisplayMode) SupportsRichOutput() bool {
	return displayMode >= DisplayModeTUI
}

// IsDisplayModeInteractive returns true if running interactively
func (displayMode DisplayMode) IsDisplayModeInteractive() bool {
	return displayMode == DisplayModeTUI || displayMode == DisplayModeGUI
}

// IsDisplayModeHeadless returns true if running as daemon/service
func (displayMode DisplayMode) IsDisplayModeHeadless() bool {
	return displayMode == DisplayModeHeadless
}
