//go:build gui && !linux && !darwin && !windows && !freebsd && !netbsd && !openbsd

package gui

import "errors"

func setAutostart(bool, string) error {
	return errors.New("per-user autostart is unsupported on this platform")
}

func autostartEnabled() bool { return false }
