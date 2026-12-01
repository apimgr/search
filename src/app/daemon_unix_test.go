//go:build !windows

package app

import (
	"os/exec"
	"testing"
)

func TestConfigureDaemonCommandDetachesSession(t *testing.T) {
	command := exec.Command("unused")
	configureDaemonCommand(command)
	if command.SysProcAttr == nil || !command.SysProcAttr.Setsid {
		t.Fatal("daemon command must create a new session")
	}
}
