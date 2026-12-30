package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/netguard"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/proc"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"
)

var errRunning = errors.New("a connection is still running. Press Ctrl-C in its window first")

func errNeedAdmin(cmd string) error {
	how := "Run it again with sudo: sudo ./tether.sh " + cmd
	if runtime.GOOS == "windows" {
		how = "Open PowerShell with \"Run as administrator\" and run it again"
	}
	msg := "this changes network settings, so it needs admin rights. " + how
	if cmd == "connect" {
		msg += ".\nOr use --mode local, which needs none"
	}
	return errors.New(msg)
}

func cmdRestore(args []string) int {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	forget := fs.String("forget", "", "")
	if code := parse(fs, args); code >= 0 {
		return code
	}
	if err := stopOrphans(); err != nil {
		return fail(err)
	}
	store := stateStore()
	st, err := store.Pending()
	if err != nil {
		return fail(err)
	}
	s, serr := readSession(tunnelSessionPath())
	if st == nil && s == nil && serr == nil {
		say("Nothing to restore. The network settings are as they should be.")
		return exitOK
	}
	if !proc.IsAdmin() {
		return fail(errNeedAdmin("restore"))
	}
	lock, err := proc.TryLock(lockPath())
	if errors.Is(err, proc.ErrLocked) {
		return fail(errRunning)
	}
	if err != nil {
		return fail(err)
	}
	defer lock.Unlock()

	// After a hard kill on macOS the engine is still running.
	if s != nil && s.engineRunning() {
		say("Stopping the engine that was left running...")
		if err := stopEngine(*s); err != nil {
			return fail(err)
		}
	}
	if st != nil {
		if *forget != "" {
			if err := forgetLink(st, *forget); err != nil {
				return fail(err)
			}
		}
		guard, err := netguard.New(runtime.GOOS, runCommand)
		if err != nil {
			return fail(err)
		}
		if err := guard.Restore(*st); err != nil {
			fmt.Fprintln(os.Stderr, "Error: the network settings could not be put back:", err)
			fmt.Fprintln(os.Stderr, "They are still saved in", store.Path)
			fmt.Fprintf(os.Stderr, "If a network adapter is gone for good, leave it out with --forget NAME. Saved: %s.\n", linkNames(st))
			return exitNotRestored
		}
		if err := store.Clear(); err != nil {
			return fail(err)
		}
	}
	if err := os.Remove(tunnelSessionPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fail(err)
	}
	say("The network settings are back to what they were.")
	return exitOK
}

// forgetLink leaves one network adapter out of what will be restored.
func forgetLink(st *netguard.State, name string) error {
	names := linkNames(st)
	n := len(st.Links)
	st.Links = slices.DeleteFunc(st.Links, func(l netguard.Link) bool { return l.Name == name })
	if len(st.Links) == n {
		return fmt.Errorf("no settings are saved for %q, only for %s", name, names)
	}
	return nil
}

func linkNames(st *netguard.State) string {
	names := make([]string, len(st.Links))
	for i, l := range st.Links {
		names[i] = l.Name
	}
	return strings.Join(names, " and ")
}

// stopOrphans stops engines of local mode whose command was killed. Only macOS
// leaves them running.
func stopOrphans() error {
	for path, s := range localSessions() {
		if proc.Alive(s.PID) {
			continue
		}
		if s.engineRunning() {
			say("Stopping the engine that was left running on port %d...", s.LocalPort)
			if err := stopEngine(s); err != nil {
				return err
			}
		}
		_ = os.Remove(path)
	}
	return nil
}

// localSessions reads the records of local mode, by path.
func localSessions() map[string]session {
	found := map[string]session{}
	dir, err := userDir()
	if err != nil {
		return found
	}
	files, _ := filepath.Glob(filepath.Join(dir, "sessions", "*.json"))
	for _, f := range files {
		if s, err := readSession(f); err == nil && s != nil {
			found[f] = *s
		}
	}
	return found
}

func stopEngine(s session) error {
	p, err := os.FindProcess(s.EnginePID)
	if err != nil {
		return err
	}
	for _, stop := range []func() error{func() error { return proc.Interrupt(p) }, p.Kill} {
		_ = stop()
		for range 50 {
			if !s.engineRunning() {
				return nil
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	return fmt.Errorf("the engine (process %d) does not stop", s.EnginePID)
}

func cmdStatus(args []string) int {
	if code := parse(flag.NewFlagSet("status", flag.ContinueOnError), args); code >= 0 {
		return code
	}
	connected, tunnelUp, code := false, false, exitOK
	s, err := readSession(tunnelSessionPath())
	if err != nil {
		return fail(err)
	}
	if s != nil && proc.Alive(s.PID) && s.engineRunning() {
		connected, tunnelUp = true, true
		say("Connected: the whole computer uses the phone at %s, since %s.",
			net.JoinHostPort(s.Host, strconv.Itoa(s.Port)), s.Since.Local().Format("15:04 on 2 Jan"))
	}
	for _, l := range localSessions() {
		if !l.engineRunning() {
			continue
		}
		connected = true
		say("Connected: the proxy at 127.0.0.1:%d uses the phone at %s, since %s.",
			l.LocalPort, net.JoinHostPort(l.Host, strconv.Itoa(l.Port)), l.Since.Local().Format("15:04 on 2 Jan"))
		if !proc.Alive(l.PID) {
			say("The command that started it is gone. Run \"restore\" to stop it.")
			code = exitNotRestored
		}
	}
	if !connected {
		say("Not connected.")
	}
	st, err := stateStore().Pending()
	if err != nil {
		return fail(err)
	}
	if st != nil && !tunnelUp {
		say("The last session did not end cleanly. The original settings of %s are saved.", linkNames(st))
		say("Run \"restore\" to put them back.")
		code = exitNotRestored
	}
	return code
}

// explain adds what to do about the errors people are likely to meet.
func explain(err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, socks5.ErrAuthRejected):
		return "the phone refused the username or password. They change every time sharing starts, so copy them from the app again"
	case errors.Is(err, socks5.ErrNoAuthOffered):
		return "something answered at that address, but it is not the sharing app: it does not ask for a password"
	case errors.Is(err, netguard.ErrPending):
		return "the last session did not end cleanly and its network settings are not restored yet. Run \"restore\" first"
	case errors.As(err, &ne) && strings.HasPrefix(err.Error(), "socks5: dial proxy"):
		return "the phone does not answer. Check that sharing is on, that this computer is on the phone's Wi-Fi, and that the address and port match the app (" + err.Error() + ")"
	}
	return err.Error()
}
