package proc

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// Isolate gives the child its own process group and has the kernel stop it when
// we die, even from a hard kill.
func Isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
}

// Runs reports whether pid is running the program at path.
func Runs(pid int, path string) bool {
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if errors.Is(err, os.ErrPermission) {
		// Another user's process, as when "status" runs without admin rights.
		b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		exe, _, _ = strings.Cut(string(b), "\x00")
		err = nil
	}
	return err == nil && strings.TrimSuffix(exe, " (deleted)") == path
}
