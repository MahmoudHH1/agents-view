//go:build !windows

package control

import (
	"os/exec"
	"syscall"
)

func signalTerminatePID(pid int) error {
	return syscall.Kill(pid, syscall.SIGTERM)
}

func detachCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
