package config

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"
)

// Truthy values (case-insensitive)
// Per AI.md PART 4: Boolean Handling
var truthyValues = map[string]bool{
	"1": true, "y": true, "t": true,
	"yes": true, "true": true, "on": true, "ok": true,
	"enable": true, "enabled": true,
	"yep": true, "yup": true, "yeah": true,
	"aye": true, "si": true, "oui": true, "da": true, "hai": true,
	"affirmative": true, "accept": true, "allow": true, "grant": true,
	"sure": true, "totally": true,
	// HTML checkbox value
	"checked": true,
}

// Falsy values (case-insensitive)
// Per AI.md PART 4: Boolean Handling
var falsyValues = map[string]bool{
	"0": true, "n": true, "f": true,
	"no": true, "false": true, "off": true,
	"disable": true, "disabled": true,
	"nope": true, "nah": true, "nay": true,
	"nein": true, "non": true, "niet": true, "iie": true, "lie": true,
	"negative": true, "reject": true, "block": true, "revoke": true,
	"deny": true, "never": true, "noway": true,
}

var invalidBooleanWarnings sync.Map

// ParseBool parses a string into a boolean using truthy/falsy values.
// Returns the parsed value and nil on success.
// Returns false and an error for invalid values.
// Empty string returns the provided default value.
// Per AI.md PART 4: Boolean Handling (NON-NEGOTIABLE)
func ParseBool(s string, defaultVal bool) (bool, error) {
	s = strings.TrimSpace(strings.ToLower(s))

	if s == "" {
		return defaultVal, nil
	}

	if truthyValues[s] {
		return true, nil
	}

	if falsyValues[s] {
		return false, nil
	}

	return false, fmt.Errorf("invalid boolean value: %q", s)
}

// NormalizeOutputColor resolves auto or a truthy/falsey color value to the
// canonical output color setting used by the display package.
func NormalizeOutputColor(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "auto") {
		return "auto", nil
	}
	enabled, err := ParseBool(value, false)
	if err != nil {
		return "", err
	}
	if enabled {
		return "on", nil
	}
	return "off", nil
}

// NormalizeOutputColorOrAuto returns the canonical output color value and
// warns once when a setting is invalid.
func NormalizeOutputColorOrAuto(setting, value string) string {
	normalized, err := NormalizeOutputColor(value)
	if err == nil {
		return normalized
	}
	if _, loaded := invalidBooleanWarnings.LoadOrStore(setting, struct{}{}); !loaded {
		slog.Warn("invalid output color, using auto", "setting", setting)
	}
	return "auto"
}

// ParseBoolOrDefault parses configuration input without making startup fail.
// Invalid values use the default and produce one warning per setting.
func ParseBoolOrDefault(name, value string, defaultValue bool) bool {
	parsed, err := ParseBool(value, defaultValue)
	if err == nil {
		return parsed
	}
	if _, loaded := invalidBooleanWarnings.LoadOrStore(name, struct{}{}); !loaded {
		slog.Warn("invalid boolean, using default", "setting", name, "value", value, "default", defaultValue)
	}
	return defaultValue
}

// IsTruthy returns true if the string is a truthy value.
// Returns false for empty, invalid, or falsy values (no error).
// Per AI.md PART 4: Boolean Handling (NON-NEGOTIABLE)
func IsTruthy(s string) bool {
	return truthyValues[strings.TrimSpace(strings.ToLower(s))]
}

// IsFalsy returns true if the string is a falsy value.
// Returns false for empty, invalid, or truthy values (no error).
// Per AI.md PART 4: Boolean Handling (NON-NEGOTIABLE)
func IsFalsy(s string) bool {
	return falsyValues[strings.TrimSpace(strings.ToLower(s))]
}
