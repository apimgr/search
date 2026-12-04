package display

import (
	"os"
	"testing"
)

// resetState calls InitOutput("auto") with a neutral TERM so every test starts
// from a known baseline.  Individual tests override env vars as needed and
// restore them in t.Cleanup.
func resetState(t *testing.T) {
	t.Helper()
	// Clear env vars that affect auto-detection before calling InitOutput.
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	previousTerminal := isTerminalFunc
	isTerminalFunc = func(int) bool { return true }
	t.Cleanup(func() { isTerminalFunc = previousTerminal })
	InitOutput("auto")
}

// setEnv is a helper that sets an env var and registers a cleanup to restore it.
func setEnv(t *testing.T, key, value string) {
	t.Helper()
	prev, hadPrev := os.LookupEnv(key)
	if value == "" {
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.Setenv(key, value); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if hadPrev {
			if err := os.Setenv(key, prev); err != nil {
				t.Errorf("restore %s: %v", key, err)
			}
		} else {
			if err := os.Unsetenv(key); err != nil {
				t.Errorf("unset %s: %v", key, err)
			}
		}
	})
}

func TestInitOutputAlways(t *testing.T) {
	resetState(t)

	InitOutput("on")

	if !IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = false after InitOutput(yes), want true")
	}
	if !IsEmojiOutputEnabled() {
		t.Error("IsEmojiOutputEnabled() = false after InitOutput(yes), want true")
	}
}

func TestInitOutputNever(t *testing.T) {
	resetState(t)

	InitOutput("off")

	if IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = true after InitOutput(no), want false")
	}
	if !IsEmojiOutputEnabled() {
		t.Error("IsEmojiOutputEnabled() = false after InitOutput(off), want unchanged auto behavior")
	}
}

func TestInitOutputAutoNoColor(t *testing.T) {
	resetState(t)

	setEnv(t, "NO_COLOR", "1")
	setEnv(t, "TERM", "xterm-256color")
	InitOutput("")

	if IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = true with NO_COLOR=1, want false")
	}
	if IsEmojiOutputEnabled() {
		t.Error("IsEmojiOutputEnabled() = true with NO_COLOR=1, want false")
	}
}

func TestInitOutputAutoDumbTerm(t *testing.T) {
	resetState(t)

	setEnv(t, "NO_COLOR", "")
	setEnv(t, "TERM", "dumb")
	InitOutput("")

	if IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = true with TERM=dumb, want false")
	}
	if IsEmojiOutputEnabled() {
		t.Error("IsEmojiOutputEnabled() = true with TERM=dumb, want false")
	}
}

func TestInitOutputAutoEmptyTerm(t *testing.T) {
	resetState(t)

	setEnv(t, "NO_COLOR", "")
	setEnv(t, "TERM", "")
	InitOutput("")

	if !IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = false with TERM unset and TTY, want true")
	}
}

func TestInitOutputAutoNormalTerm(t *testing.T) {
	resetState(t)

	setEnv(t, "TERM", "xterm-256color")
	setEnv(t, "NO_COLOR", "")
	InitOutput("auto")

	if !IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = false with TERM=xterm-256color and no NO_COLOR, want true")
	}
	if !IsEmojiOutputEnabled() {
		t.Error("IsEmojiOutputEnabled() = false with TERM=xterm-256color and no NO_COLOR, want true")
	}
}

func TestInitOutputAutoRequiresTerminal(t *testing.T) {
	resetState(t)
	setEnv(t, "TERM", "xterm-256color")
	setEnv(t, "NO_COLOR", "")
	previousTerminal := isTerminalFunc
	isTerminalFunc = func(int) bool { return false }
	InitOutput("auto")
	if IsColorOutputEnabled() || IsEmojiOutputEnabled() {
		t.Fatalf("auto output enabled for a redirected stream: color=%v emoji=%v", IsColorOutputEnabled(), IsEmojiOutputEnabled())
	}
	isTerminalFunc = previousTerminal
}

func TestInitOutputForcedColorStillRequiresTerminal(t *testing.T) {
	resetState(t)
	previousTerminal := isTerminalFunc
	isTerminalFunc = func(int) bool { return false }
	InitOutput("on")
	if IsColorOutputEnabled() {
		t.Fatal("forced color enabled for a redirected stream")
	}
	isTerminalFunc = previousTerminal
}

func TestApplyOutputConfigPriorityAndConstraints(t *testing.T) {
	tests := []struct {
		name             string
		terminal         bool
		term             string
		noColor          string
		flag             string
		environmentColor string
		configColor      string
		emoji            *bool
		wantColor        bool
		wantEmoji        bool
	}{
		{name: "no color blocks config", terminal: true, term: "xterm", noColor: "1", configColor: "on"},
		{name: "environment overrides config", terminal: true, term: "xterm", environmentColor: "off", configColor: "on", wantEmoji: true},
		{name: "no color blocks emoji override", terminal: true, term: "xterm", noColor: "1", emoji: boolPointer(true)},
		{name: "dumb blocks config", terminal: true, term: "dumb", configColor: "on", emoji: boolPointer(true)},
		{name: "cli on forces color on dumb", terminal: true, term: "dumb", flag: "on", wantColor: true},
		{name: "pipe ignores config and cli", term: "xterm", flag: "on", configColor: "on", emoji: boolPointer(true)},
		{name: "no color blocks cli and emoji", terminal: true, term: "xterm", noColor: "1", flag: "on", configColor: "on", emoji: boolPointer(true)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetState(t)
			t.Setenv("TERM", test.term)
			t.Setenv("NO_COLOR", test.noColor)
			isTerminalFunc = func(int) bool { return test.terminal }
			InitOutput(test.flag)
			ApplyOutputConfig(test.environmentColor, test.configColor, test.emoji)
			if got := IsColorOutputEnabled(); got != test.wantColor {
				t.Errorf("color enabled = %v, want %v", got, test.wantColor)
			}
			if got := IsEmojiOutputEnabled(); got != test.wantEmoji {
				t.Errorf("emoji enabled = %v, want %v", got, test.wantEmoji)
			}
		})
	}
}

func boolPointer(value bool) *bool { return &value }

func TestEmojiRequiresBothOutputStreamsToBeTerminals(t *testing.T) {
	resetState(t)
	setEnv(t, "TERM", "xterm-256color")
	setEnv(t, "NO_COLOR", "")
	previousStderr := os.Stderr
	_, redirectedStderr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = redirectedStderr
	t.Cleanup(func() {
		os.Stderr = previousStderr
		_ = redirectedStderr.Close()
	})
	stdoutFD := int(os.Stdout.Fd())
	previousTerminal := isTerminalFunc
	isTerminalFunc = func(fd int) bool { return fd == stdoutFD }
	t.Cleanup(func() { isTerminalFunc = previousTerminal })
	InitOutput("auto")
	if !IsColorOutputEnabled() {
		t.Fatal("color should remain enabled for the terminal stdout stream")
	}
	if IsEmojiOutputEnabled() {
		t.Fatal("emoji should be disabled when the stderr stream is redirected")
	}
}

func TestColorEnabledWithForce(t *testing.T) {
	resetState(t)

	InitOutput("on")
	if !IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = false after yes, want true")
	}

	InitOutput("off")
	if IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = true after no, want false")
	}

	// auto with a real terminal environment
	setEnv(t, "TERM", "xterm-256color")
	setEnv(t, "NO_COLOR", "")
	InitOutput("auto")
	if !IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = false after auto with xterm-256color, want true")
	}
}

func TestEmojiFunction(t *testing.T) {
	resetState(t)

	InitOutput("on")
	got := Emoji("🔍", "search")
	if got != "🔍" {
		t.Errorf("Emoji() = %q with emojis enabled, want 🔍", got)
	}

	InitOutput("off")
	got = Emoji("🔍", "search")
	if got != "🔍" {
		t.Errorf("Emoji() = %q with color off, want emoji unchanged", got)
	}
}

func TestColorEnabledReflectsForceFlag(t *testing.T) {
	resetState(t)

	// Explicit color cannot override NO_COLOR.
	setEnv(t, "NO_COLOR", "1")
	InitOutput("on")
	if IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = true: NO_COLOR must block explicit color")
	}

	// Explicit off blocks a capable terminal.
	setEnv(t, "TERM", "xterm-256color")
	setEnv(t, "NO_COLOR", "")
	InitOutput("off")
	if IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = true: never flag should override good TERM")
	}
}
