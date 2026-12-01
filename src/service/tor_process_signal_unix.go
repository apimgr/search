//go:build !windows

package service

import (
	"os"
	"syscall"
)

func signalTorProcess(process *os.Process) error {
	return process.Signal(syscall.SIGTERM)
}
