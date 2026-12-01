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

	InitOutput("always")

	if !IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = false after InitOutput(always), want true")
	}
	if !IsEmojiOutputEnabled() {
		t.Error("IsEmojiOutputEnabled() = false after InitOutput(always), want true")
	}
}

func TestInitOutputNever(t *testing.T) {
	resetState(t)

	InitOutput("never")

	if IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = true after InitOutput(never), want false")
	}
	if IsEmojiOutputEnabled() {
		t.Error("IsEmojiOutputEnabled() = true after InitOutput(never), want false")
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

	if IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = true with TERM unset, want false")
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
	InitOutput("yes")
	if IsColorOutputEnabled() {
		t.Fatal("forced color enabled for a redirected stream")
	}
	isTerminalFunc = previousTerminal
}

func TestEmojiRequiresBothOutputStreamsToBeTerminals(t *testing.T) {
	resetState(t)
	setEnv(t, "TERM", "xterm-256color")
	setEnv(t, "NO_COLOR", "")
	stdoutFD := int(os.Stdout.Fd())
	previousTerminal := isTerminalFunc
	isTerminalFunc = func(fd int) bool { return fd == stdoutFD }
	InitOutput("auto")
	if !IsColorOutputEnabled() {
		t.Fatal("color should remain enabled for the terminal stdout stream")
	}
	if IsEmojiOutputEnabled() {
		t.Fatal("emoji should be disabled when the stderr stream is redirected")
	}
	isTerminalFunc = previousTerminal
}

func TestColorEnabledWithForce(t *testing.T) {
	resetState(t)

	InitOutput("always")
	if !IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = false after always, want true")
	}

	InitOutput("never")
	if IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = true after never, want false")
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

	InitOutput("always")
	got := Emoji("🔍", "search")
	if got != "🔍" {
		t.Errorf("Emoji() = %q with emojis enabled, want 🔍", got)
	}

	InitOutput("never")
	got = Emoji("🔍", "search")
	if got != "search" {
		t.Errorf("Emoji() = %q with emojis disabled, want search", got)
	}
}

func TestColorEnabledReflectsForceFlag(t *testing.T) {
	resetState(t)

	// colorForce=always overrides env
	setEnv(t, "NO_COLOR", "1")
	InitOutput("always")
	if !IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = false: always flag should override NO_COLOR")
	}

	// colorForce=never overrides a good terminal
	setEnv(t, "TERM", "xterm-256color")
	setEnv(t, "NO_COLOR", "")
	InitOutput("never")
	if IsColorOutputEnabled() {
		t.Error("IsColorOutputEnabled() = true: never flag should override good TERM")
	}
}
