//go:build windows
// +build windows

package server

import (
	"golang.org/x/sys/windows"
)

const stillActive = 259

// isProcessRunning checks if a process with the given PID exists (Windows).
// Uses the Windows process API without CGO bindings.
func isProcessRunning(pid int) bool {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	var exitCode uint32
	return windows.GetExitCodeProcess(handle, &exitCode) == nil && exitCode == stillActive
}

// isOurProcess verifies the process is actually our binary (not a PID reuse) on Windows.
// Uses the Windows process API to get the process image name.
func isOurProcess(pid int) bool {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	var buffer [windows.MAX_PATH]uint16
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return false
	}
	return sameExecutableName(windows.UTF16ToString(buffer[:size]))
}
