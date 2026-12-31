package proc

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/brand"
)

// Isolate gives the child its own process group, so Ctrl-C reaches only us.
func Isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}

// Shield keeps Ctrl-C away from a short-lived tool.
func Shield(cmd *exec.Cmd) { Isolate(cmd) }

// IgnoreInterrupts does nothing here: a tool gets a group of its own from the
// start, and ignoring Ctrl-C would make Go end this process.
func IgnoreInterrupts() {}

// job closes, and so ends the child, when our process ends for any reason.
var job = sync.OnceValues(func() (windows.Handle, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	_, err = windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	return h, err
})

// Adopt ties the started child's life to ours.
func Adopt(cmd *exec.Cmd) error {
	j, err := job()
	if err != nil {
		return err
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.AssignProcessToJobObject(j, h)
}

// Interrupt asks a process started with Isolate to exit.
func Interrupt(p *os.Process) error {
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(p.Pid))
}

// IsAdmin reports whether we may change network settings.
func IsAdmin() bool { return windows.GetCurrentProcessToken().IsElevated() }

// AdminOnly returns an error unless only an admin can change what is in dir. On
// Windows that means a folder of ours in Program Files, where nobody else may
// create one.
func AdminOnly(dir string) error {
	programs, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return err
	}
	at, real, err := existing(dir)
	if err != nil {
		return err
	}
	rest, err := filepath.Rel(at, dir)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(programs, filepath.Join(real, rest))
	if err != nil || !strings.HasPrefix(strings.ToLower(rel), brand.ID) {
		return fmt.Errorf("%s is not safe to use with admin rights, because it is not a folder of this program in %s", dir, programs)
	}
	return nil
}

// Alive reports whether pid exists.
func Alive(pid int) bool {
	_, ok := image(pid)
	return ok
}

// Runs reports whether pid is running the program at path.
func Runs(pid int, path string) bool {
	exe, ok := image(pid)
	return ok && strings.EqualFold(exe, path)
}

func image(pid int) (string, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(h)
	// An exited process can still be opened while something holds a handle to it.
	const stillActive = 259
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil || code != stillActive {
		return "", false
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return "", true
	}
	return windows.UTF16ToString(buf[:n]), true
}

func lockFile(f *os.File) error {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0, new(windows.Overlapped))
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrLocked
	}
	return err
}
