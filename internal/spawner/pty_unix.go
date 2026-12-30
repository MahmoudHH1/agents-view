//go:build linux

package spawner

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

const (
	ioctlTIOCSPTLCK = 0x40045431
	ioctlTIOCGPTN   = 0x80045430
	ioctlTIOCSWINSZ = 0x5414

	defaultPTYCols = 100
	defaultPTYRows = 32
)

type ptyWinsize struct {
	Rows uint16
	Cols uint16
	X    uint16
	Y    uint16
}

// openPTY allocates a Linux POSIX pseudo-terminal pair (/dev/ptmx + /dev/pts/<n>)
// with a default 100x32 terminal window size using standard library syscalls only.
func openPTY() (master *os.File, slave *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("open /dev/ptmx: %w", err)
	}

	var unlock int32
	if err := withFileFD(master, func(fd uintptr) syscall.Errno {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(ioctlTIOCSPTLCK), uintptr(unsafe.Pointer(&unlock)))
		return errno
	}); err != nil {
		_ = master.Close()
		return nil, nil, fmt.Errorf("ioctl TIOCSPTLCK: %w", err)
	}

	var ptyNum uint32
	if err := withFileFD(master, func(fd uintptr) syscall.Errno {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(ioctlTIOCGPTN), uintptr(unsafe.Pointer(&ptyNum)))
		return errno
	}); err != nil {
		_ = master.Close()
		return nil, nil, fmt.Errorf("ioctl TIOCGPTN: %w", err)
	}

	slavePath := fmt.Sprintf("/dev/pts/%d", ptyNum)
	slave, err = os.OpenFile(slavePath, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		_ = master.Close()
		return nil, nil, fmt.Errorf("open slave pty %s: %w", slavePath, err)
	}

	ws := ptyWinsize{
		Rows: defaultPTYRows,
		Cols: defaultPTYCols,
	}
	_ = withFileFD(master, func(fd uintptr) syscall.Errno {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(ioctlTIOCSWINSZ), uintptr(unsafe.Pointer(&ws)))
		return errno
	})

	return master, slave, nil
}

func withFileFD(f *os.File, fn func(fd uintptr) syscall.Errno) error {
	var errno syscall.Errno
	if rawConn, err := f.SyscallConn(); err == nil {
		if ctrlErr := rawConn.Control(func(fd uintptr) {
			errno = fn(fd)
		}); ctrlErr != nil {
			return ctrlErr
		}
	} else {
		errno = fn(f.Fd())
	}
	if errno != 0 {
		return errno
	}
	return nil
}

func configureCmdProcAttr(cmd *exec.Cmd, usePTY bool) {
	if usePTY {
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Setsid:  true,
			Setctty: true,
		}
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func terminateProcess(_ *exec.Cmd, pid int, force bool) error {
	if pid <= 0 {
		return nil
	}
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	if err := syscall.Kill(-pid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}
