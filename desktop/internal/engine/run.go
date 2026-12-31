package engine

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/proc"
)

// startTimeout is how long the engine may take to report that it is running.
const startTimeout = 30 * time.Second

// stopGrace is how long the engine may take to remove its interface and routes
// before it is killed. Tests shorten it.
var stopGrace = 5 * time.Second

// Check asks the engine to validate a config without running it.
func Check(ctx context.Context, bin string, config []byte) error {
	cmd := exec.CommandContext(ctx, bin, "check", "-c", "stdin")
	cmd.Stdin = bytes.NewReader(config)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("engine: sing-box rejected the configuration: %w: %s", err, lastLine(string(out)))
	}
	return nil
}

// Process is a running engine.
type Process struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error // valid once done is closed

	mu   sync.Mutex
	tail []string // recent warnings and errors, for the message after a crash
}

// Start runs the engine and waits until it reports that it is up. The config
// goes in on stdin, so the password is in neither the arguments nor a file.
//
// The engine's log names every site the computer visits. Only its warnings and
// errors are kept, in memory; verbose, when set, receives every line.
//
// record is called with the process ID as soon as there is one. Only once it has
// returned does the engine get its config: without that it does nothing, so there
// is never a working engine that "restore" cannot find.
func Start(ctx context.Context, bin string, config []byte, record func(pid int) error, verbose func(string)) (*Process, error) {
	p := &Process{cmd: exec.Command(bin, "run", "-c", "stdin"), done: make(chan struct{})}
	stdin, err := p.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	proc.Isolate(p.cmd)
	pr, pw := io.Pipe()
	p.cmd.Stdout, p.cmd.Stderr = pw, pw

	started := make(chan struct{})
	logDone := make(chan struct{})
	go func() {
		defer close(logDone)
		p.readLog(pr, started, verbose)
	}()

	startErr := make(chan error, 1)
	go func() {
		// Linux ties the "kill the child when the parent dies" setting to the
		// thread that started it, so that thread has to live as long as the child.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		err := p.cmd.Start()
		if err == nil {
			err = proc.Adopt(p.cmd)
			if err != nil {
				_ = p.cmd.Process.Kill()
				_ = p.cmd.Wait()
			}
		}
		startErr <- err
		if err != nil {
			pw.Close()
			return
		}
		err = p.cmd.Wait()
		pw.Close()
		<-logDone
		p.err = err
		close(p.done)
	}()
	if err := <-startErr; err != nil {
		return nil, fmt.Errorf("engine: could not start sing-box: %w", err)
	}
	if err := record(p.PID()); err != nil {
		p.Stop()
		return nil, err
	}
	go func() {
		_, _ = stdin.Write(config) // fails only if the engine is gone, and that is noticed below
		stdin.Close()
	}()

	timer := time.NewTimer(startTimeout)
	defer timer.Stop()
	select {
	case <-started:
		return p, nil
	case <-p.done:
		return nil, p.Err()
	case <-timer.C:
		p.Stop()
		return nil, errors.New("engine: sing-box did not start in time")
	case <-ctx.Done():
		p.Stop()
		return nil, ctx.Err()
	}
}

// PID of the engine.
func (p *Process) PID() int { return p.cmd.Process.Pid }

// Done is closed when the engine has exited.
func (p *Process) Done() <-chan struct{} { return p.done }

// Err describes an exit nobody asked for. Call it only after Done is closed.
func (p *Process) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	msg := "engine: sing-box stopped unexpectedly"
	if p.err != nil {
		msg += " (" + p.err.Error() + ")"
	}
	if len(p.tail) > 0 {
		msg += ": " + p.tail[len(p.tail)-1]
	}
	return errors.New(msg)
}

// Stop asks the engine to clean up after itself and exit, and kills it if it
// does not. It returns once the engine is gone.
func (p *Process) Stop() {
	select {
	case <-p.done:
		return
	default:
	}
	if err := proc.Interrupt(p.cmd.Process); err == nil {
		select {
		case <-p.done:
			return
		case <-time.After(stopGrace):
		}
	}
	_ = p.cmd.Process.Kill()
	<-p.done
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

func (p *Process) readLog(r io.Reader, started chan<- struct{}, verbose func(string)) {
	up := false
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := ansi.ReplaceAllString(sc.Text(), "")
		if !up && strings.Contains(line, "sing-box started") {
			up = true
			close(started)
		}
		if verbose != nil {
			verbose(line)
		}
		if !strings.HasPrefix(line, "INFO") && !strings.HasPrefix(line, "DEBUG") && line != "" {
			p.mu.Lock()
			if p.tail = append(p.tail, line); len(p.tail) > 20 {
				p.tail = p.tail[1:]
			}
			p.mu.Unlock()
		}
	}
	_, _ = io.Copy(io.Discard, r) // an oversized line must not block the engine
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(ansi.ReplaceAllString(s, "")), "\n")
	return lines[len(lines)-1]
}
