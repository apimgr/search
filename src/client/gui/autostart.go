//go:build gui && !freebsd && !netbsd && !openbsd

package gui

import "os"

// SetAutostart enables or removes this user's GUI login entry.
func SetAutostart(enabled bool) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	return setAutostart(enabled, executable)
}

// AutostartEnabled reports whether this user's login entry exists.
func AutostartEnabled() bool { return autostartEnabled() }
