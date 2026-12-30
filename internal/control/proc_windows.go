//go:build windows

package control

import (
	"os"
	"os/exec"
)

func signalTerminatePID(pid int) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Kill()
}

func detachCmd(_ *exec.Cmd) {}
