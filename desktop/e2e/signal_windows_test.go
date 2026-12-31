package e2e

import (
	"os"
	"os/exec"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// Windows sends console events to a whole process group, so the command needs
// one of its own or the test would interrupt itself.
func ownGroup(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}

func interrupt(p *os.Process) {
	windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(p.Pid))
}

// killBoth kills the command. Its job object takes the engine along.
func killBoth(command, _ *os.Process) { command.Kill() }

func interruptGroup(p *os.Process) { interrupt(p) }

// testScriptAsUser has nobody here: GitHub's Windows asks no admin for permission.
func testScriptAsUser(t *testing.T, _ *world, _ string, _ func(*testing.T)) {
	t.Skip("the admin prompt needs a person")
}
