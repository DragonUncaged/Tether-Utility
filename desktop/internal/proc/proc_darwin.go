package proc

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// Isolate gives the child its own process group. macOS cannot tie a child's life
// to ours, so after a hard kill the engine keeps running until "restore" stops
// it.
func Isolate(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// Runs reports whether pid is running the program at path.
func Runs(pid int, path string) bool {
	out, err := exec.Command("/bin/ps", "-p", strconv.Itoa(pid), "-o", "comm=").Output()
	return err == nil && strings.TrimSpace(string(out)) == path
}
