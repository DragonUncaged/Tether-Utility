//go:build unix

package proc

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

// Interrupt asks a process to exit.
func Interrupt(p *os.Process) error { return p.Signal(syscall.SIGTERM) }

// Shield keeps the terminal's Ctrl-C away from a short-lived tool.
func Shield(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// Adopt does nothing here; see Isolate.
func Adopt(*exec.Cmd) error { return nil }

// IsAdmin reports whether we may change network settings.
func IsAdmin() bool { return os.Geteuid() == 0 }

// Alive reports whether pid exists.
func Alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func lockFile(f *os.File) error {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return ErrLocked
	}
	return err
}
