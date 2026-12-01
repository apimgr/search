package display

import (
	"os"
	"runtime"

	"golang.org/x/term"
)

// Package-level function variables for testing
// These can be replaced in tests to mock system calls
var (
	isTerminalFunc = term.IsTerminal
	getSizeFunc    = term.GetSize
)

// Package-level state for emoji and color output
// Per AI.md PART 8: NO_COLOR and TERM=dumb disable colors AND emojis
var (
	emojiEnabled = true
	colorEnabled = true
	// nil = auto, true = always, false = never
	colorForce *bool
)

// InitOutput initializes color and emoji output state based on environment
// Per AI.md PART 8: Must be called early, before any output
// colorFlag: "auto", "yes", or "no" (from --color flag)
// Accepted values are "auto", "yes", and "no".
func InitOutput(colorFlag string) {
	stdoutIsTerminal := isTerminalFunc(int(os.Stdout.Fd()))
	stderrIsTerminal := isTerminalFunc(int(os.Stderr.Fd()))
	// Handle --color flag (highest priority)
	// Per AI.md PART 8: --color {auto|yes|no}
	switch colorFlag {
	case "yes":
		t := true
		colorForce = &t
		colorEnabled = stdoutIsTerminal
		emojiEnabled = stdoutIsTerminal && stderrIsTerminal && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
		return
	case "no":
		f := false
		colorForce = &f
		colorEnabled = false
		emojiEnabled = false
		return
	}
	// "auto" or empty - reset any forced state and continue with detection
	colorForce = nil

	// Check NO_COLOR environment variable (standard)
	if os.Getenv("NO_COLOR") != "" || !stdoutIsTerminal {
		colorEnabled = false
		emojiEnabled = false
		return
	}

	// Check TERM environment variable
	term := os.Getenv("TERM")
	if term == "" || term == "dumb" {
		colorEnabled = false
		emojiEnabled = false
		return
	}

	// Default: enabled
	colorEnabled = true
	emojiEnabled = stdoutIsTerminal && stderrIsTerminal
}

// ApplyOutputConfig applies the output.color and output.emoji configuration
// after a binary has loaded its file-backed configuration.
func ApplyOutputConfig(environmentColor, configColor string, emojiOverride *bool) {
	stdoutIsTerminal := isTerminalFunc(int(os.Stdout.Fd()))
	stderrIsTerminal := isTerminalFunc(int(os.Stderr.Fd()))
	termDumb := os.Getenv("TERM") == "dumb"
	if !stdoutIsTerminal {
		colorEnabled = false
		emojiEnabled = false
		return
	}

	if colorForce == nil {
		color := configColor
		if environmentColor != "" {
			color = environmentColor
		}
		switch color {
		case "yes":
			colorEnabled = !termDumb
		case "no":
			colorEnabled = false
		default:
			colorEnabled = !termDumb && os.Getenv("NO_COLOR") == ""
		}
	}

	if termDumb || !stderrIsTerminal {
		emojiEnabled = false
	} else if emojiOverride != nil {
		emojiEnabled = *emojiOverride
	} else {
		emojiEnabled = os.Getenv("NO_COLOR") == ""
	}
}

// IsColorOutputEnabled returns whether color output is enabled
// Per AI.md PART 8: NO_COLOR disables colors
func IsColorOutputEnabled() bool {
	if colorForce != nil {
		return *colorForce && isTerminalFunc(int(os.Stdout.Fd()))
	}
	return colorEnabled
}

// IsEmojiOutputEnabled returns whether emoji output is enabled
// Per AI.md PART 8: NO_COLOR disables both colors AND emojis
func IsEmojiOutputEnabled() bool {
	return emojiEnabled
}

// Emoji returns the emoji if enabled, otherwise the fallback text
// Per AI.md PART 8: NO_COLOR disables both colors AND emojis
func Emoji(icon, fallback string) string {
	if emojiEnabled {
		return icon
	}
	return fallback
}

// DisplayType represents the type of display available
type DisplayType string

const (
	DisplayTypeNone    DisplayType = "none"
	DisplayTypeX11     DisplayType = "x11"
	DisplayTypeWayland DisplayType = "wayland"
	DisplayTypeWindows DisplayType = "windows"
	DisplayTypeMacOS   DisplayType = "macos"
)

// DisplayEnv represents the detected display environment
type DisplayEnv struct {
	// Display availability
	// X11, Wayland, Windows, macOS display available
	HasDisplay bool
	// Type of display: x11, wayland, windows, macos, none
	DisplayType DisplayType

	// Terminal state
	// stdout is a TTY
	IsTerminal bool
	// Terminal columns (0 if no terminal)
	Cols int
	// Terminal rows (0 if no terminal)
	Rows int

	// Remote session detection
	// Running over SSH
	IsSSH bool
	// Running over mosh
	IsMosh bool
	// Running in GNU screen
	IsScreen bool
	// Running in tmux
	IsTmux bool

	// Environment
	// Runtime OS (linux, darwin, windows, freebsd, etc.)
	OS string
	// Terminal supports colors
	HasColor bool
}

// DetectDisplayEnv detects the current display environment
func DetectDisplayEnv() DisplayEnv {
	env := DisplayEnv{
		OS:          runtime.GOOS,
		DisplayType: DisplayTypeNone,
	}

	// Terminal detection
	env.IsTerminal = isTerminalFunc(int(os.Stdout.Fd()))
	if env.IsTerminal {
		cols, rows, err := getSizeFunc(int(os.Stdout.Fd()))
		if err == nil {
			env.Cols = cols
			env.Rows = rows
		}
	}

	// Remote session detection
	env.IsSSH = os.Getenv("SSH_CLIENT") != "" || os.Getenv("SSH_TTY") != "" || os.Getenv("SSH_CONNECTION") != ""
	env.IsMosh = os.Getenv("MOSH") != "" || os.Getenv("MOSH_CONNECTION") != ""
	env.IsScreen = os.Getenv("STY") != ""
	env.IsTmux = os.Getenv("TMUX") != ""

	// Color support detection
	env.HasColor = detectColorSupport()

	// Platform-specific display detection
	env.detectPlatformDisplay()

	return env
}

// detectColorSupport checks if the terminal supports colors
func detectColorSupport() bool {
	// Check NO_COLOR environment variable (standard)
	if os.Getenv("NO_COLOR") != "" {
		return false
	}

	// Check TERM environment variable
	termEnv := os.Getenv("TERM")
	if termEnv == "" || termEnv == "dumb" {
		return false
	}

	// Check COLORTERM for truecolor support
	if os.Getenv("COLORTERM") != "" {
		return true
	}

	// Check FORCE_COLOR
	if os.Getenv("FORCE_COLOR") != "" {
		return true
	}

	// Most modern terminals support color
	return true
}

// DetectDisplayMode determines the appropriate display mode based on environment.
// Per AI.md PART 7: TERM=dumb forces CLI mode (no TUI, no ANSI escapes).
func (e DisplayEnv) DetectDisplayMode() DisplayMode {
	// If not a terminal and no display, we're headless
	if !e.IsTerminal && !e.HasDisplay {
		return DisplayModeHeadless
	}

	// TERM=dumb: force CLI mode — no TUI, no ANSI escapes, no spinners
	if os.Getenv("TERM") == "dumb" {
		return DisplayModeCLI
	}

	// If we have a GUI display and not over SSH, GUI mode is available
	if e.HasDisplay && !e.IsSSH && !e.IsMosh {
		return DisplayModeGUI
	}

	// If we have a terminal, use TUI mode
	if e.IsTerminal {
		return DisplayModeTUI
	}

	// Default to CLI mode
	return DisplayModeCLI
}

// detectMacOSDisplay follows the platform rule: macOS is display-capable unless remote.
func (e *DisplayEnv) detectMacOSDisplay() {
	if e.IsSSH || e.IsMosh {
		e.HasDisplay = false
		e.DisplayType = DisplayTypeNone
		return
	}
	e.HasDisplay = true
	e.DisplayType = DisplayTypeMacOS
}

// IsDisplayEnvironmentRemoteSession returns true if running in a remote session
func (e DisplayEnv) IsDisplayEnvironmentRemoteSession() bool {
	return e.IsSSH || e.IsMosh
}

// IsTerminalMultiplexerActive returns true if running in a terminal multiplexer
func (e DisplayEnv) IsTerminalMultiplexerActive() bool {
	return e.IsScreen || e.IsTmux
}

// TerminalSize returns the terminal size or default values
func (e DisplayEnv) TerminalSize() (cols, rows int) {
	if e.Cols > 0 && e.Rows > 0 {
		return e.Cols, e.Rows
	}
	// Default terminal size
	return 80, 24
}
