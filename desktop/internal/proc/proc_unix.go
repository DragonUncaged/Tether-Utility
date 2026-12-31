//go:build unix

package proc

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"golang.org/x/sys/unix"
)

// Interrupt asks a process to exit.
func Interrupt(p *os.Process) error { return p.Signal(syscall.SIGTERM) }

// Shield keeps the terminal's Ctrl-C away from a short-lived tool.
func Shield(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// IgnoreInterrupts makes this process and the tools it starts from now on deaf to
// Ctrl-C and the like. Shield alone leaves a gap: a new process is still in our
// group for a moment.
func IgnoreInterrupts() { signal.Ignore(os.Interrupt, syscall.SIGTERM, syscall.SIGHUP) }

// Adopt does nothing here; see Isolate.
func Adopt(*exec.Cmd) error { return nil }

// IsAdmin reports whether we may change network settings.
func IsAdmin() bool { return os.Geteuid() == 0 }

// AdminOnly returns an error unless only an admin can change what is in dir. If
// dir does not exist yet, the folder it would be made in counts.
func AdminOnly(dir string) error {
	dir, real, err := existing(dir)
	if err != nil {
		return err
	}
	for _, start := range []string{dir, real} { // a link must be out of reach as well
		for p := start; ; p = filepath.Dir(p) {
			fi, err := os.Lstat(p)
			if err != nil {
				return err
			}
			st := fi.Sys().(*syscall.Stat_t)
			adminGroup := st.Gid == 0 || runtime.GOOS == "darwin" && st.Gid == 80
			open := fi.Mode().Perm()&0o002 != 0 || fi.Mode().Perm()&0o020 != 0 && !adminGroup
			switch {
			case fi.Mode()&os.ModeSymlink != 0: // has no permissions of its own
				open = false
			case p != start && fi.Mode()&os.ModeSticky != 0: // like /tmp: others cannot replace what is in it
				open = false
			}
			if st.Uid != 0 || open {
				return fmt.Errorf("%s is not safe to use with admin rights, because other programs can change %s", dir, p)
			}
			if p == filepath.Dir(p) {
				break
			}
		}
	}
	return nil
}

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
