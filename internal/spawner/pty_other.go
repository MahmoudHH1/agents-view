//go:build !linux

package spawner

import (
	"errors"
	"os"
	"os/exec"
)

func openPTY() (master *os.File, slave *os.File, err error) {
	return nil, nil, errors.New("pty unsupported on this OS")
}

func configureCmdProcAttr(_ *exec.Cmd, _ bool) {}

func terminateProcess(cmd *exec.Cmd, _ int, force bool) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	var err error
	if force {
		err = cmd.Process.Kill()
	} else {
		err = cmd.Process.Signal(os.Interrupt)
		if err != nil && !errors.Is(err, os.ErrProcessDone) {
			err = cmd.Process.Kill()
		}
	}
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return err
}
