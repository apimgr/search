package postal

import "regexp"

var usZIPPattern = regexp.MustCompile(`^(\d{5})(?:-\d{4})?$`)

// NormalizeUSZIP validates a US ZIP or ZIP+4 code and returns its five-digit ZIP.
func NormalizeUSZIP(value string) (string, bool) {
	match := usZIPPattern.FindStringSubmatch(value)
	if len(match) != 2 {
		return "", false
	}
	return match[1], true
}
