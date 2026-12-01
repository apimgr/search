//go:build !windows

package scheduler

import "golang.org/x/sys/unix"

func processExists(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := unix.Kill(pid, 0)
	return err == nil || err == unix.EPERM
}
