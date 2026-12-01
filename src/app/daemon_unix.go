//go:build !windows

package app

import (
	"os/exec"
	"syscall"
)

func configureDaemonCommand(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
