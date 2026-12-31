// Package proc holds the operating system details of running the engine as a
// child process: keeping the terminal's Ctrl-C away from it, stopping it
// cleanly, making sure it does not outlive us, and locking.
package proc

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrLocked means another process holds the lock.
var ErrLocked = errors.New("proc: already locked")

// Lock is an exclusive lock that the system releases when the process dies.
type Lock struct{ f *os.File }

// TryLock takes the lock on path or returns ErrLocked at once.
func TryLock(path string) (*Lock, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		f.Close()
		return nil, err
	}
	return &Lock{f}, nil
}

// existing returns the nearest folder at or above dir that exists, as it is
// written and with links resolved.
func existing(dir string) (at, real string, err error) {
	if at, err = filepath.Abs(dir); err != nil {
		return "", "", err
	}
	for {
		real, err = filepath.EvalSymlinks(at)
		if !errors.Is(err, os.ErrNotExist) || at == filepath.Dir(at) {
			return at, real, err
		}
		at = filepath.Dir(at)
	}
}

// Unlock releases the lock.
func (l *Lock) Unlock() { l.f.Close() }
