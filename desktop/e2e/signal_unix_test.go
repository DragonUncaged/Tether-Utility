//go:build !windows

package e2e

import (
	"os"
	"os/exec"
	"syscall"
)

func ownGroup(*exec.Cmd) {}

// killBoth leaves the engine no chance to clean up when the command dies.
func killBoth(command, engine *os.Process) {
	command.Signal(syscall.SIGSTOP)
	engine.Kill()
	command.Kill()
}

func interrupt(p *os.Process) { p.Signal(os.Interrupt) }
