//go:build !windows

package e2e

import (
	"os"
	"os/exec"
	"syscall"
)

// ownGroup lets interruptGroup reach the command without reaching the test.
func ownGroup(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// killBoth leaves the engine no chance to clean up when the command dies.
func killBoth(command, engine *os.Process) {
	command.Signal(syscall.SIGSTOP)
	engine.Kill()
	command.Kill()
}

// interruptGroup does what Ctrl-C in a terminal does: every program in the group
// gets it.
func interruptGroup(p *os.Process) { syscall.Kill(-p.Pid, syscall.SIGINT) }

func interrupt(p *os.Process) { p.Signal(os.Interrupt) }
