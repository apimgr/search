//go:build windows

package service

import "os"

func signalTorProcess(process *os.Process) error {
	return process.Kill()
}
