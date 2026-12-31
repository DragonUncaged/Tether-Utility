package main

import (
	"context"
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
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/probe"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/proc"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"
)

var errRunning = errors.New("a connection is still running. Press Ctrl-C in its window first")

func errNeedAdmin(cmd string) error {
	how := "Run ./tether.sh " + cmd + ", which asks for the admin password"
	if runtime.GOOS == "windows" {
		how = "Open PowerShell with \"Run as administrator\" and run it again"
	}
	return errors.New("this changes network settings, so it needs admin rights. " + how)
}

func restoreFlags(forget *string) *flag.FlagSet {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.StringVar(forget, "forget", "", "")
	return fs
}

func cmdRestore(args []string) int {
	var forget string
	if code := parse(restoreFlags(&forget), args); code >= 0 {
		return code
	}
	if err := trustDirs(); err != nil {
		return fail(err)
	}
	if err := stopOrphans(); err != nil {
		return fail(err)
	}
	s, st, err := unfinished()
	if err != nil {
		return fail(err)
	}
	if s == nil && st == nil {
		say("Nothing to restore. The network settings are as they should be.")
		return exitOK
	}
	if !proc.IsAdmin() {
		return fail(errNeedAdmin("restore"))
	}
	return restoreTunnel(forget, runCommand)
}

// unfinished reads what a whole-computer session has left. If one of the two
// records cannot be read, neither may be acted on or deleted.
func unfinished() (*session, *netguard.State, error) {
	st, err := stateStore().Pending()
	if err != nil {
		return nil, nil, err
	}
	s, err := readSession(tunnelSessionPath())
	if err != nil {
		return nil, nil, fmt.Errorf("cannot tell whether the engine is still running, so nothing was restored: %w. Restart the computer, delete that file and run \"restore\" again", err)
	}
	return s, st, nil
}

// restoreTunnel stops the engine if it is still there and puts the settings back.
func restoreTunnel(forget string, run netguard.Runner) int {
	lock, err := proc.TryLock(lockPath())
	if errors.Is(err, proc.ErrLocked) {
		return fail(errRunning)
	}
	if err != nil {
		return fail(err)
	}
	defer lock.Unlock()

	// Only now can no other command change the records any more.
	s, st, err := unfinished()
	if err != nil {
		return fail(err)
	}
	// After a hard kill on macOS the engine is still running.
	if s != nil && s.engineRunning() {
		say("Stopping the engine that was left running...")
		if err := stopEngine(*s); err != nil {
			return fail(err)
		}
	}
	if st != nil {
		if forget != "" {
			if err := forgetLink(st, forget); err != nil {
				return fail(err)
			}
		}
		guard, err := netguard.New(runtime.GOOS, run)
		if err != nil {
			return fail(err)
		}
		store := stateStore()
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
	if err := trustDirs(); err != nil {
		return fail(err)
	}
	running, tunnelUp, code := false, false, exitOK
	s, err := readSession(tunnelSessionPath())
	if err != nil {
		return fail(err)
	}
	if s != nil && proc.Alive(s.PID) && s.engineRunning() {
		running, tunnelUp = true, true
		s.report("the whole computer")
	}
	for _, l := range localSessions() {
		if !l.engineRunning() {
			continue
		}
		running = true
		l.report(fmt.Sprintf("the proxy at 127.0.0.1:%d", l.LocalPort))
		if !proc.Alive(l.PID) {
			say("The command that started it is gone. Run \"restore\" to stop it.")
			code = exitNotRestored
		}
	}
	if !running {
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

// report says how a running connection is doing. The engine runs on when the phone
// is gone, so ask the phone. That sends no password.
func (s session) report(what string) {
	phone := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	if !s.Ready {
		say("Starting: %s does not use the phone at %s yet.", what, phone)
		return
	}
	switch answer := probe.Probe(context.Background(), s.Host, s.Port, 3*time.Second); {
	case answer.Unreached:
		// The connection itself may be fine: it is another program, with other rights.
		say("Not sure: this command cannot reach the phone at %s. If pages load, all is well and only this command is kept away from it. If they do not, the phone does not answer.", phone)
	case !answer.OK:
		say("No connection: the phone at %s does not answer. Until it does, %s has no internet.", phone, what)
	case answer.AuthRequired == s.NoLogin:
		say("No connection: %s. Press Ctrl-C and connect again.", loginChanged(answer.AuthRequired))
	case s.Refused:
		say("No connection: the phone at %s has a new username or password. Press Ctrl-C and connect again.", phone)
	case s.noRoom():
		say("No connection: %s Until there is room again, %s has no internet.", deviceLimit, what)
	default:
		say("Connected: %s uses the phone at %s, since %s.", what, phone, s.Since.Local().Format("15:04 on 2 Jan"))
	}
}

// noRoom tells whether the phone turns this computer away. Without a login it asks the
// phone. With one it cannot, and relies on what the running connection has noticed.
func (s session) noRoom() bool {
	if !s.NoLogin {
		return s.Full
	}
	err := socks5.CheckPlace(context.Background(), s.Host, s.Port, socks5.Auth{}, 3*time.Second)
	return errors.Is(err, socks5.ErrDeviceLimit)
}

// deviceLimit is worded as in the phone apps.
const deviceLimit = "The other phone already serves as many devices as its owner allows."

// loginChanged says that the setting in the app is not what it was when connecting.
func loginChanged(wanted bool) string {
	if wanted {
		return "the phone now wants a login"
	}
	return "the phone no longer takes a login"
}

func errNoAnswer(detail string) error {
	return fmt.Errorf("the phone does not answer. Check that sharing is on, that this computer is on the phone's Wi-Fi, and that the address and port match the app (%s)", detail)
}

// explain adds what to do about the errors people are likely to meet.
func explain(err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, socks5.ErrAuthRejected):
		return "the phone refused the username or password. Use the ones that the app shows while it is sharing"
	case errors.Is(err, socks5.ErrLoginWanted), errors.Is(err, socks5.ErrNoLoginWanted):
		return loginChanged(errors.Is(err, socks5.ErrLoginWanted)) + ". Connect again"
	case errors.Is(err, socks5.ErrDeviceLimit):
		return deviceLimit
	case errors.Is(err, netguard.ErrPending):
		return "the last session did not end cleanly and its network settings are not restored yet. Run \"restore\" first"
	case errors.As(err, &ne) && strings.HasPrefix(err.Error(), "socks5: dial proxy"):
		return errNoAnswer(err.Error()).Error()
	}
	return err.Error()
}
