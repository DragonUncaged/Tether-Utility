package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/discovery"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/engine"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/netguard"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/probe"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/proc"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5test"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/testdir"
)

// TestMain lets the test binary play an engine that just runs.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_ENGINE") != "" {
		time.Sleep(time.Minute)
		return
	}
	os.Exit(m.Run())
}

const pairing = `{"v":1,"t":"tether-utility","socks":{"h":"192.168.43.1","p":1081,"auth":{"user":"u","pass":"secret-pass"}}}`

const openPairing = `{"v":1,"t":"tether-utility","socks":{"h":"192.168.43.1","p":1081}}`

// network is what the fake input finds: phones by address, true for one that wants a login.
type network struct {
	gateway string
	phones  map[string]bool
}

func (n network) input(stdin string, env map[string]string) *input {
	found := func(host string, port int) (discovery.Found, bool) {
		login, ok := n.phones[net.JoinHostPort(host, strconv.Itoa(port))]
		return discovery.Found{Host: host, Port: port, Login: login}, ok
	}
	return &input{
		in:     bufio.NewReader(strings.NewReader(stdin)),
		secret: func(string) (string, error) { return "typed-secret", nil },
		getenv: func(k string) string { return env[k] },
		lookup: func(h string) ([]net.IP, error) {
			if h == "phone.test" {
				return []net.IP{net.ParseIP("fe80::1"), net.IPv4(10, 0, 0, 7)}, nil
			}
			return nil, errors.New("no such host")
		},
		probe: func(host string, port int) probe.Result {
			f, ok := found(host, port)
			if !ok {
				return probe.Result{Err: "dial: nobody there"}
			}
			return probe.Result{OK: true, AuthRequired: f.Login}
		},
		atGateway: func(ports []int) (discovery.Found, bool) {
			for _, p := range ports {
				if f, ok := found(n.gateway, p); ok {
					return f, true
				}
			}
			return discovery.Found{}, false
		},
		scan: func(port int) (discovery.Found, bool) {
			for addr := range n.phones {
				if host, p, _ := net.SplitHostPort(addr); p == strconv.Itoa(port) {
					return found(host, port)
				}
			}
			return discovery.Found{}, false
		},
	}
}

func TestResolve(t *testing.T) {
	const gw = "192.168.43.1"
	at := func(addr string, login bool) network { return network{gw, map[string]bool{addr: login}} }
	locked, open := at(gw+":1080", true), at(gw+":1080", false)
	elsewhere := at("192.168.43.77:1080", false)
	full := phoneFlags{host: gw, user: "u"}
	pass := map[string]string{"TETHER_PASSWORD": "p"}
	for name, c := range map[string]struct {
		net      network
		flags    phoneFlags
		stdin    string
		env      map[string]string
		terminal bool
		want     phone  // on success
		err      string // part of the message otherwise
	}{
		// Nothing to type.
		"the gateway, no login":           {net: open, want: phone{host: gw, port: 1080}},
		"the gateway, on a terminal":      {net: open, terminal: true, want: phone{host: gw, port: 1080}},
		"the gateway, another port":       {net: at(gw+":1083", false), want: phone{host: gw, port: 1083}},
		"the gateway, the port given":     {net: at(gw+":4000", false), flags: phoneFlags{port: 4000}, want: phone{host: gw, port: 4000}},
		"the gateway, not the port given": {net: open, flags: phoneFlags{port: 4000}, err: "no sharing phone found"},
		"a host, no login":                {net: open, flags: phoneFlags{host: gw}, want: phone{host: gw, port: 1080}},
		"pairing text without a login":    {net: at(gw+":1081", false), flags: phoneFlags{qr: true}, stdin: openPairing, want: phone{host: gw, port: 1081}},

		// A login that is not needed does no harm.
		"needless login":         {net: open, flags: full, env: pass, want: phone{host: gw, port: 1080}},
		"needless user":          {net: open, flags: full, terminal: true, want: phone{host: gw, port: 1080}},
		"needless pairing login": {net: at(gw+":1081", false), flags: phoneFlags{qr: true}, stdin: pairing, want: phone{host: gw, port: 1081}},

		// Any other device must be confirmed.
		"elsewhere, yes":           {net: elsewhere, terminal: true, stdin: "Yes\n", want: phone{host: "192.168.43.77", port: 1080}},
		"elsewhere, no":            {net: elsewhere, terminal: true, stdin: "no\n", err: "not connected"},
		"elsewhere, just enter":    {net: elsewhere, terminal: true, stdin: "\n", err: "not connected"},
		"elsewhere, no one to ask": {net: elsewhere, stdin: "yes\n", err: "--host 192.168.43.77"},
		"nobody":                   {net: network{gateway: gw}, terminal: true, err: "no sharing phone found"},

		"the gateway, with a login": {net: locked, terminal: true, stdin: "u\n",
			want: phone{gw, 1080, socks5.Auth{User: "u", Pass: "typed-secret"}}},
		"password from the environment": {net: locked, flags: full, env: pass,
			want: phone{gw, 1080, socks5.Auth{User: "u", Pass: "p"}}},
		"password from a pipe": {net: locked, flags: full, stdin: "p w\r\n",
			want: phone{gw, 1080, socks5.Auth{User: "u", Pass: "p w"}}},
		"password typed": {net: locked, flags: full, terminal: true,
			want: phone{gw, 1080, socks5.Auth{User: "u", Pass: "typed-secret"}}},
		"a host name": {net: at("10.0.0.7:1", true), flags: phoneFlags{host: "phone.test", port: 1, user: "u"}, stdin: "p",
			want: phone{"10.0.0.7", 1, socks5.Auth{User: "u", Pass: "p"}}},
		"pairing text from a pipe": {net: at(gw+":1081", true), flags: phoneFlags{qr: true}, stdin: pairing + "\n",
			want: phone{gw, 1081, socks5.Auth{User: "u", Pass: "secret-pass"}}},
		"password from a pipe, marked": {net: locked, flags: full, stdin: "\ufeffp w\r\n",
			want: phone{gw, 1080, socks5.Auth{User: "u", Pass: "p w"}}},
		"pairing text from a pipe, marked": {net: at(gw+":1081", true), flags: phoneFlags{qr: true}, stdin: "\ufeff" + pairing + "\r\n",
			want: phone{gw, 1081, socks5.Auth{User: "u", Pass: "secret-pass"}}},
		"pairing text from the environment": {net: at(gw+":1081", true), env: map[string]string{"TETHER_QR": pairing},
			want: phone{gw, 1081, socks5.Auth{User: "u", Pass: "secret-pass"}}},

		"old pairing text":    {net: at(gw+":1081", true), flags: phoneFlags{qr: true}, stdin: openPairing, err: "this pairing text has none"},
		"phone gone":          {net: network{gateway: gw}, flags: full, stdin: "p", err: "does not answer"},
		"no user":             {net: locked, stdin: "p", err: "--user is missing"},
		"no password":         {net: locked, flags: full, err: "no password was given"},
		"both ways":           {net: open, flags: phoneFlags{qr: true, host: "1.2.3.4"}, err: "not both"},
		"port out of range":   {net: open, flags: phoneFlags{host: "1.2.3.4", port: 70000}, err: "70000"},
		"unknown host":        {net: open, flags: phoneFlags{host: "nope"}, err: "nope"},
		"just a Wi-Fi QR":     {net: open, flags: phoneFlags{qr: true}, stdin: "WIFI:S:x;T:WPA;P:y;;", err: "not the pairing text"},
		"damaged pairing":     {net: open, flags: phoneFlags{qr: true}, stdin: pairing[:50]},
		"overlong pairing":    {net: open, flags: phoneFlags{qr: true}, stdin: pairing + strings.Repeat("x", 5000)},
		"password over limit": {net: locked, flags: full, stdin: strings.Repeat("p", 256)},
	} {
		t.Run(name, func(t *testing.T) {
			in := c.net.input(c.stdin, c.env)
			in.terminal = c.terminal
			got, err := c.flags.resolve(in)
			if c.want != (phone{}) {
				if err != nil || got != c.want {
					t.Fatalf("got %+v, %v; want %+v", got, err, c.want)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Fatalf("got %+v, %v; want an error with %q", got, err, c.err)
			}
			if strings.Contains(err.Error(), "secret-pass") {
				t.Errorf("the message shows the password: %v", err)
			}
		})
	}
}

// capture runs the command and returns the exit code and all it printed.
func capture(t *testing.T, stdin string, args ...string) (int, string) {
	t.Helper()
	return captureFunc(t, stdin, func() int { return run(args) })
}

func captureFunc(t *testing.T, stdin string, f func() int) (int, string) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	if err := os.WriteFile(in, []byte(stdin), 0o600); err != nil {
		t.Fatal(err)
	}
	fin, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer fin.Close()
	out, err := os.Create(filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	oldIn, oldOut, oldErr := os.Stdin, os.Stdout, os.Stderr
	os.Stdin, os.Stdout, os.Stderr = fin, out, out
	code := f()
	os.Stdin, os.Stdout, os.Stderr = oldIn, oldOut, oldErr
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(out)
	if err != nil {
		t.Fatal(err)
	}
	return code, string(b)
}

// printed decodes what a command printed.
func printed[T any](t *testing.T, stdin string, args ...string) (v T) {
	t.Helper()
	code, out := capture(t, stdin, args...)
	if err := json.Unmarshal([]byte(out), &v); code != exitOK || err != nil {
		t.Fatalf("exit %d, %v:\n%s", code, err, out)
	}
	if strings.Contains(out, "secret-pass") {
		t.Error("the password was printed")
	}
	return v
}

func TestQRCommand(t *testing.T) {
	type auth struct{ User, Pass string }
	type socks struct {
		H    string
		P    int
		Auth auth
	}
	for _, before := range []string{"", "\ufeff"} {
		got := printed[struct{ Socks socks }](t, before+pairing, "qr")
		if want := (socks{"192.168.43.1", 1081, auth{"u", hidden}}); got.Socks != want {
			t.Errorf("after %q: got %+v, want %+v", before, got.Socks, want)
		}
	}
}

func TestConfigCommand(t *testing.T) {
	type outbound struct {
		Type, Tag, Server, Username, Password string
		Port                                  int `json:"server_port"`
	}
	type rule struct {
		CIDR     []string `json:"ip_cidr"`
		Outbound string
	}
	got := printed[struct {
		Outbounds []outbound
		Route     struct {
			Final string
			Rules []rule
		}
	}](t, "", "config", "--host", "192.168.43.1", "--port", "1081", "--user", "u")
	want := outbound{"socks", "phone", "192.168.43.1", "u", hidden, 1081}
	if len(got.Outbounds) == 0 || got.Outbounds[0] != want || got.Route.Final != "phone" {
		t.Errorf("traffic goes to %+v, final %q; want %+v", got.Outbounds, got.Route.Final, want)
	}
	// Only the phone itself is reached directly.
	var direct []string
	for _, r := range got.Route.Rules {
		if r.Outbound == "direct" {
			direct = append(direct, r.CIDR...)
		}
	}
	if !reflect.DeepEqual(direct, []string{"192.168.43.1/32"}) {
		t.Errorf("reached directly: %q", direct)
	}
}

func TestCommands(t *testing.T) {
	t.Setenv("TETHER_STATE_DIR", testdir.New(t))
	t.Setenv("TETHER_CACHE_DIR", testdir.New(t))
	t.Setenv("TETHER_QR", "")
	t.Setenv("TETHER_PASSWORD", "")
	for name, c := range map[string]struct {
		args  []string
		stdin string
		code  int
		want  string
	}{
		"nothing":            {nil, "", exitUsage, "Commands"},
		"help":               {[]string{"help"}, "", exitOK, "connect options"},
		"help for connect":   {[]string{"connect", "-h"}, "", exitOK, "connect options"},
		"unknown command":    {[]string{"conect"}, "", exitUsage, `"conect"`},
		"unknown option":     {[]string{"connect", "--pasword", "x"}, "", exitUsage, "pasword"},
		"unknown mode":       {[]string{"connect", "--mode", "system"}, "", exitUsage, "tunnel or local"},
		"status":             {[]string{"status"}, "", exitOK, "Not connected."},
		"nothing to restore": {[]string{"restore"}, "", exitOK, "Nothing to restore."},
		"probe without host": {[]string{"probe"}, "", exitUsage, "--host"},
		"not a pairing text": {[]string{"qr"}, "192.168.43.1:1080", exitFailed, "not the app's pairing text"},
		"config, no login":   {[]string{"config", "--host", "192.168.43.1"}, "", exitOK, "192.168.43.1"},
		"config for IPv6":    {[]string{"config", "--host", "fd00::1"}, "", exitFailed, "IPv4"},
	} {
		t.Run(name, func(t *testing.T) {
			code, out := capture(t, c.stdin, c.args...)
			if code != c.code || !strings.Contains(out, c.want) {
				t.Errorf("exit %d, want %d with %q:\n%s", code, c.code, c.want, out)
			}
			if strings.Contains(out, "secret-pass") {
				t.Error("the password was printed")
			}
		})
	}
}

// People choose no mode, so nothing they read may speak of one.
func TestNoModeInSight(t *testing.T) {
	texts := map[string]string{"an error": errNeedAdmin("connect").Error(), "the device limit": explain(socks5.ErrDeviceLimit)}
	_, texts["help"] = capture(t, "", "help")
	for what, text := range texts {
		for _, word := range []string{"--mode", "--local-port", "tunnel"} {
			if strings.Contains(text, word) {
				t.Errorf("%s mentions %q:\n%s", what, word, text)
			}
		}
	}
}

func TestNeedsAdmin(t *testing.T) {
	dir := testdir.New(t)
	t.Setenv("TETHER_STATE_DIR", dir)
	t.Setenv("TETHER_CACHE_DIR", testdir.New(t))
	check := func(want bool, args ...string) {
		t.Helper()
		want = want && !proc.IsAdmin()
		code, out := capture(t, "", append([]string{"needs-admin"}, args...)...)
		if (code == exitOK) != want || out != "" {
			t.Errorf("%q: exit %d, want admin rights: %v\n%s", args, code, want, out)
		}
	}
	check(true, "connect")
	check(true, "connect", "--host", "192.168.43.1", "--user", "a b")
	check(true, "connect", "--mode", "tunnel")
	check(false, "connect", "--mode", "local")
	check(false, "connect", "--mode=local", "--qr")
	// The command itself explains these, without asking for a password first.
	check(false, "connect", "--mode", "system")
	check(false, "connect", "--pasword", "x")
	check(false, "connect", "-h")
	check(false, "connect", "extra")
	check(false)
	check(false, "status")
	check(false, "help")

	check(false, "restore")
	if err := stateStore().Save(netguard.State{Version: 1, Platform: runtime.GOOS}); err != nil {
		t.Fatal(err)
	}
	check(true, "restore")
	check(true, "restore", "--forget", "Ethernet 2")
	check(false, "restore", "--forgot")
	if err := stateStore().Clear(); err != nil {
		t.Fatal(err)
	}
	if err := (session{PID: 1}).write(tunnelSessionPath()); err != nil {
		t.Fatal(err)
	}
	check(true, "restore")
}

// An admin does not see what local mode has left behind, so that has to be gone
// before the password is asked for.
func TestNeedsAdminCleansUpLocalMode(t *testing.T) {
	if proc.IsAdmin() {
		t.Skip("an admin is never asked")
	}
	cache := testdir.New(t)
	t.Setenv("TETHER_STATE_DIR", testdir.New(t))
	t.Setenv("TETHER_CACHE_DIR", cache)
	s := fakeEngine(t)
	s.PID, s.LocalPort = 1<<30, 2080 // a command that is gone
	if err := s.write(filepath.Join(cache, "sessions", "1.json")); err != nil {
		t.Fatal(err)
	}
	if code, out := capture(t, "", "needs-admin", "restore"); code == exitOK || s.engineRunning() || !strings.Contains(out, "port 2080") {
		t.Errorf("exit %d, engine running: %v\n%s", code, s.engineRunning(), out)
	}
}

func TestOwnWindowWaits(t *testing.T) {
	t.Setenv("TETHER_STATE_DIR", testdir.New(t))
	t.Setenv("TETHER_CACHE_DIR", testdir.New(t))
	const wait = "Press Enter to close this window."
	for name, c := range map[string]struct {
		args []string
		code int
		says string
	}{
		"an error in connect": {[]string{"connect", "--mode", "local", "--port", "70000", "--host", "1.2.3.4"}, exitFailed, "70000"},
		"restore":             {[]string{"restore"}, exitOK, "Nothing to restore."},
		"a normal end":        {[]string{"connect", "-h"}, exitOK, "connect options"},
		"nothing":             {nil, exitUsage, "Commands"},
	} {
		if code, out := capture(t, "\n", append([]string{"own-window"}, c.args...)...); code != c.code ||
			!strings.Contains(out, c.says) || !strings.HasSuffix(out, wait) {
			t.Errorf("%s: exit %d, want %d, %q and then %q:\n%s", name, code, c.code, c.says, wait, out)
		}
	}
}

// Somebody will put the password at the end of the line. Do not repeat it.
func TestExtraArgumentIsNotEchoed(t *testing.T) {
	code, out := capture(t, "", "connect", "--host", "192.168.43.1", "hunter2")
	if code != exitUsage || strings.Contains(out, "hunter2") {
		t.Errorf("exit %d: %s", code, out)
	}
}

func TestDamagedState(t *testing.T) {
	for _, name := range []string{"network-restore.json", "session.json"} {
		dir := testdir.New(t)
		t.Setenv("TETHER_STATE_DIR", dir)
		t.Setenv("TETHER_CACHE_DIR", testdir.New(t))
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, cmd := range []string{"status", "restore"} {
			if code, out := capture(t, "", cmd); code == exitOK || !strings.Contains(out, "damaged") {
				t.Errorf("%s with a damaged %s: exit %d: %s", cmd, name, code, out)
			}
		}
	}
}

const noRoom = "The other phone already serves as many devices as its owner allows."

func TestConnectNeedsRoom(t *testing.T) {
	for name, c := range map[string]struct {
		mode string
		auth socks5.Auth
	}{
		"no login": {socks5test.ModeOpen, socks5.Auth{}},
		"a login":  {socks5test.ModeOK, socks5.Auth{User: socks5test.User, Pass: socks5test.Pass}},
	} {
		for _, full := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, full: %v", name, full), func(t *testing.T) {
				state, cache := testdir.New(t), testdir.New(t)
				t.Setenv("TETHER_STATE_DIR", state)
				t.Setenv("TETHER_CACHE_DIR", cache)
				t.Setenv("TETHER_QR", "")
				t.Setenv("TETHER_PASSWORD", c.auth.Pass)
				// A file in place of the engine's folder: connect gets no further than that,
				// so this test downloads nothing and changes no settings.
				for _, dir := range []string{state, cache} {
					if err := os.WriteFile(filepath.Join(dir, "engine"), nil, 0o600); err != nil {
						t.Fatal(err)
					}
				}
				sharing, err := socks5test.Listen(socks5test.Options{Mode: c.mode, Full: full})
				if err != nil {
					t.Fatal(err)
				}
				defer sharing.Close()
				at := phone{auth: c.auth}
				at.host, at.port = sharing.HostPort()

				check := func(what string, code int, out string) {
					t.Helper()
					if code != exitFailed || strings.Contains(out, "Error: "+noRoom) != full || strings.Contains(out, "Connected") {
						t.Errorf("%s: exit %d:\n%s", what, code, out)
					}
					if !full && !strings.Contains(out, string(filepath.Separator)+"engine") {
						t.Errorf("%s: it does not go on to the engine:\n%s", what, out)
					}
					for _, dir := range []string{state, cache} {
						if left, err := os.ReadDir(dir); err != nil || len(left) != 1 {
							t.Errorf("%s: it left %v, %v", what, left, err)
						}
					}
				}
				code, out := captureFunc(t, "", func() int {
					return (&connection{ph: at, mode: engine.ModeTunnel}).run(t.Context())
				})
				check("the whole computer", code, out)

				ln, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				local := ln.Addr().(*net.TCPAddr).Port
				ln.Close()
				args := []string{"connect", "--mode", "local", "--local-port", strconv.Itoa(local), "--host", at.host, "--port", strconv.Itoa(at.port)}
				if c.auth.User != "" {
					args = append(args, "--user", c.auth.User)
				}
				code, out = capture(t, "", args...)
				check("the command", code, out)
			})
		}
	}
}

// fakeEngine starts a process that a session record can point to.
func fakeEngine(t *testing.T) session {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if real, err := filepath.EvalSymlinks(self); err == nil {
		self = real
	}
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), "FAKE_ENGINE=1")
	proc.Isolate(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	t.Cleanup(func() { cmd.Process.Kill(); <-done })
	s := session{Host: "127.0.0.1", Port: 1, PID: os.Getpid(), EnginePID: cmd.Process.Pid, Engine: self, Since: time.Unix(1, 0)}
	for range 100 { // until the system knows its name
		if s.engineRunning() {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the fake engine is not recognised")
	return s
}

func TestStatusAsksThePhone(t *testing.T) {
	state, cache := testdir.New(t), testdir.New(t)
	t.Setenv("TETHER_STATE_DIR", state)
	t.Setenv("TETHER_CACHE_DIR", cache)
	phone, err := socks5test.Start(socks5test.ModeOK)
	if err != nil {
		t.Fatal(err)
	}
	defer phone.Close()
	s := fakeEngine(t)
	s.Host, s.Port = phone.HostPort()
	s.LocalPort = 2080
	check := func(when string, want ...string) {
		t.Helper()
		code, out := capture(t, "", "status")
		if code != exitOK || strings.Count(out, "\n") != 2 || strings.Contains(out, "Not connected") {
			t.Errorf("%s: exit %d, want a line for each of the two connections:\n%s", when, code, out)
		}
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			for _, w := range want {
				if !strings.Contains(line, w) {
					t.Errorf("%s: %q does not say %q", when, line, w)
				}
			}
			if want[0] != "Connected:" && strings.Contains(line, "Connected:") {
				t.Errorf("%s: %q", when, line)
			}
		}
	}
	write := func() {
		t.Helper()
		if err := errors.Join(s.write(tunnelSessionPath()), s.write(filepath.Join(cache, "sessions", "1.json"))); err != nil {
			t.Fatal(err)
		}
	}
	write()
	check("while the engine starts", "Starting:")
	s.Ready = true
	write()
	check("when it is up", "Connected:", "uses the phone at")
	s.Refused = true
	write()
	check("when sharing was restarted", "No connection:", "new username or password")
	s.Refused = false
	s.NoLogin = true
	write()
	check("when the phone wants a login now", "No connection:", "now wants a login")
	open, err := socks5test.Start(socks5test.ModeOpen)
	if err != nil {
		t.Fatal(err)
	}
	defer open.Close()
	locked := s
	fullOpen, err := socks5test.Listen(socks5test.Options{Mode: socks5test.ModeOpen, Full: true})
	if err != nil {
		t.Fatal(err)
	}
	defer fullOpen.Close()
	s.Host, s.Port = fullOpen.HostPort()
	write()
	check("when the phone has no room, without a login", "No connection:", noRoom)
	s.Host, s.Port = open.HostPort()
	s.Full = true // the phone itself knows better
	write()
	check("without a login", "Connected:", "uses the phone at")
	s.Full = false
	write()
	check("without a login, and never full", "Connected:", "uses the phone at")
	s.NoLogin = false
	write()
	check("when the phone takes no login any more", "No connection:", "no longer takes a login")
	s = locked
	s.NoLogin = false
	s.Full = true
	write()
	check("when the phone has no room, with a login", "No connection:", noRoom)
	s.Full = false
	write()
	check("when it has room again", "Connected:", "uses the phone at")
	phone.Close()
	check("when the phone has stopped sharing", "No connection:", "does not answer", "has no internet")
	s.Host = "255.255.255.255" // nothing can connect there, and nothing is sent
	write()
	check("when the command cannot look", "Not sure:", "If pages load, all is well")
	if _, out := capture(t, "", "status"); strings.Contains(out, "no internet") {
		t.Errorf("it claims what it cannot know:\n%s", out)
	}
}

// pace sets how often watch looks at the phone, for one test.
func pace(t *testing.T, healthy, missing time.Duration) {
	h, m := healthEvery, missingEvery
	t.Cleanup(func() { healthEvery, missingEvery = h, m })
	healthEvery, missingEvery = healthy, missing
}

// Every look wakes the phone up, so there may be only a few while all is well, and none
// of them may use the phone's internet.
func TestWatchLeavesAHealthyPhoneAlone(t *testing.T) {
	if healthEvery < time.Minute || missingEvery > 10*time.Second {
		t.Errorf("it looks every %v, and every %v while the phone is missing", healthEvery, missingEvery)
	}
	pace(t, 500*time.Millisecond, 5*time.Millisecond)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var looks, sites atomic.Int64
	var missing atomic.Bool
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			looks.Add(1)
			if !missing.Load() {
				io.ReadFull(c, make([]byte, 3)) // the greeting of a computer without a login
				c.Write([]byte{5, 0})
				var request [10]byte
				if _, err := io.ReadFull(c, request[:]); err == nil {
					if request[1] != socks5.CmdUDPAssociate {
						sites.Add(1)
					}
					c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
				}
			}
			c.Close()
		}
	}()
	c := &connection{ph: phone{host: "127.0.0.1", port: ln.Addr().(*net.TCPAddr).Port}, mode: engine.ModeLocal}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	record := filepath.Join(t.TempDir(), "s.json")
	go func() { defer close(done); c.watch(ctx, &engine.Process{}, c.note("", record)) }()
	defer func() { cancel(); <-done }()

	time.Sleep(1200 * time.Millisecond)
	if n := looks.Load(); n < 1 || n > 2 {
		t.Errorf("%d looks at a healthy phone, want 2", n)
	}
	missing.Store(true)
	from, start := looks.Load(), time.Now()
	for looks.Load() < from+20 {
		if time.Since(start) > 5*time.Second { // the healthy pace would take 10
			t.Fatalf("only %d looks at a missing phone", looks.Load()-from)
		}
		time.Sleep(time.Millisecond)
	}
	missing.Store(false)
	time.Sleep(300 * time.Millisecond) // it is found again
	from = looks.Load()
	time.Sleep(1200 * time.Millisecond)
	if n := looks.Load() - from; n > 3 {
		t.Errorf("%d looks after the phone came back, want 2 or 3", n)
	}
	if n := sites.Load(); n != 0 {
		t.Errorf("the phone was asked for %d connections to the internet", n)
	}
}

// Another device can take this computer's place while no look fails.
func TestWatchNoticesTheDeviceLimit(t *testing.T) {
	pace(t, 20*time.Millisecond, 20*time.Millisecond)
	for name, c := range map[string]struct {
		mode string
		auth socks5.Auth
	}{
		"no login": {socks5test.ModeOpen, socks5.Auth{}},
		"a login":  {socks5test.ModeOK, socks5.Auth{User: socks5test.User, Pass: socks5test.Pass}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("TETHER_STATE_DIR", testdir.New(t))
			t.Setenv("TETHER_CACHE_DIR", testdir.New(t))
			sharing, err := socks5test.Start(c.mode)
			if err != nil {
				t.Fatal(err)
			}
			defer sharing.Close()
			at := phone{auth: c.auth}
			at.host, at.port = sharing.HostPort()
			s := fakeEngine(t)
			s.Host, s.Port, s.NoLogin = at.host, at.port, c.auth == socks5.Auth{}
			n := &note{tunnelSessionPath(), s}
			if err := n.ready(); err != nil {
				t.Fatal(err)
			}
			if _, out := capture(t, "", "status"); !strings.Contains(out, "Connected: ") {
				t.Errorf("before, status says %q", out)
			}

			_, out := captureFunc(t, "", func() int {
				ctx, cancel := context.WithCancel(t.Context())
				done := make(chan struct{})
				go func() {
					defer close(done)
					(&connection{ph: at, mode: engine.ModeLocal}).watch(ctx, &engine.Process{}, n)
				}()
				defer func() { cancel(); <-done }()
				time.Sleep(10 * healthEvery)
				sharing.SetFull(true)
				// The second refusal shows that watch is done with the first.
				from := len(sharing.Requests())
				for start := time.Now(); len(sharing.Requests()) < from+2 && time.Since(start) < 5*time.Second; {
					time.Sleep(time.Millisecond)
				}
				return exitOK
			})
			if !strings.HasPrefix(out, "No connection: "+noRoom) || strings.Count(out, "\n") != 1 {
				t.Errorf("it says %q", out)
			}
			if _, out := capture(t, "", "status"); !strings.HasPrefix(out, "No connection: "+noRoom) {
				t.Errorf("status says %q", out)
			}
		})
	}
}

func TestWatchSaysWhatChanged(t *testing.T) {
	pace(t, 20*time.Millisecond, 20*time.Millisecond)
	login := socks5.Auth{User: socks5test.User, Pass: socks5test.Pass}
	for name, c := range map[string]struct {
		auth          socks5.Auth
		before, after socks5test.Options
		want          string
	}{
		"a login is wanted now": {socks5.Auth{}, socks5test.Options{Mode: socks5test.ModeOpen}, socks5test.Options{}, "the phone now wants a login"},
		"no login is taken now": {login, socks5test.Options{}, socks5test.Options{Mode: socks5test.ModeOpen}, "the phone no longer takes a login"},
		"a new password":        {login, socks5test.Options{}, socks5test.Options{User: "new", Pass: "new"}, "different username or password"},
		"no room, no login":     {socks5.Auth{}, socks5test.Options{Mode: socks5test.ModeOpen}, socks5test.Options{Mode: socks5test.ModeOpen, Full: true}, noRoom},
		"no room, a login":      {login, socks5test.Options{}, socks5test.Options{Full: true}, noRoom},
	} {
		t.Run(name, func(t *testing.T) {
			sharing, err := socks5test.Listen(c.before)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { sharing.Close() }()
			at := phone{auth: c.auth}
			at.host, at.port = sharing.HostPort()
			restart := func(o socks5test.Options) {
				t.Helper()
				o.Addr = at.addr()
				again, err := socks5test.Listen(o)
				if err != nil {
					t.Fatal(err)
				}
				sharing = again
			}

			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			lines := make(chan string, 100)
			go func() {
				defer close(lines)
				for sc := bufio.NewScanner(r); sc.Scan(); {
					lines <- sc.Text()
				}
			}()
			next := func(want string) {
				t.Helper()
				select {
				case got := <-lines:
					if !strings.Contains(got, want) {
						t.Fatalf("it says %q, want %q", got, want)
					}
				case <-time.After(20 * time.Second):
					t.Fatalf("it never says %q", want)
				}
			}

			record := filepath.Join(t.TempDir(), "s.json")
			full := func(want bool) {
				t.Helper()
				if s, err := readSession(record); err != nil || s != nil && s.Full != want || s == nil && want {
					t.Errorf("the record for status is %+v, %v; want full: %v", s, err, want)
				}
			}
			conn := &connection{ph: at, mode: engine.ModeLocal}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)
			stdout := os.Stdout
			os.Stdout = w
			go func() {
				done <- conn.watch(ctx, &engine.Process{}, conn.note("", record))
			}()
			defer func() {
				cancel()
				if err := <-done; err != nil {
					t.Error(err)
				}
				os.Stdout = stdout
				w.Close()
				for line := range lines {
					t.Errorf("it also says %q", line)
				}
			}()

			sharing.Close()
			next("The phone has stopped answering")
			restart(c.after)
			next(c.want)
			full(c.want == noRoom)
			time.Sleep(10 * healthEvery)
			sharing.Close()
			time.Sleep(10 * healthEvery)
			restart(c.after)
			time.Sleep(10 * healthEvery)
			sharing.Close()
			restart(c.before)
			next("The phone is back.")
			full(false)
		})
	}
}

func TestRestoreTunnel(t *testing.T) {
	t.Setenv("TETHER_CACHE_DIR", testdir.New(t))
	setup := func() {
		t.Helper()
		t.Setenv("TETHER_STATE_DIR", testdir.New(t))
		// Another start of the computer and no adapters: nothing is really changed.
		if err := stateStore().Save(netguard.State{Version: 1, Platform: runtime.GOOS, BootID: "another"}); err != nil {
			t.Fatal(err)
		}
	}
	none := func(string, ...string) (string, error) { return "", nil }

	setup()
	s := fakeEngine(t)
	if err := s.write(tunnelSessionPath()); err != nil {
		t.Fatal(err)
	}
	code := restoreTunnel("", func(name string, args ...string) (string, error) {
		if s.engineRunning() {
			t.Errorf("%s runs while the engine is still there", name)
		}
		return "", nil
	})
	if st, err := stateStore().Pending(); code != exitOK || st != nil || err != nil || s.engineRunning() {
		t.Errorf("exit %d, saved: %v, %v, engine running: %v", code, st, err, s.engineRunning())
	}

	// Nobody can tell which engine to stop, so the settings have to stay saved.
	setup()
	if err := os.WriteFile(tunnelSessionPath(), []byte(`{"enginePid":`), 0o600); err != nil {
		t.Fatal(err)
	}
	code = restoreTunnel("", none)
	if st, err := stateStore().Pending(); code != exitFailed || st == nil || err != nil {
		t.Errorf("with a damaged session record: exit %d, saved: %v, %v", code, st, err)
	}
	if _, err := os.Stat(tunnelSessionPath()); err != nil {
		t.Errorf("the damaged record: %v", err)
	}

	setup()
	lock, err := proc.TryLock(lockPath())
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Unlock()
	if code := restoreTunnel("", none); code != exitFailed {
		t.Errorf("while a connection runs: exit %d", code)
	}
}

func TestForgetLink(t *testing.T) {
	st := &netguard.State{Links: []netguard.Link{{Name: "en0"}, {Name: "en7"}}}
	if err := forgetLink(st, "en9"); err == nil || !strings.Contains(err.Error(), "en0 and en7") {
		t.Errorf("an unknown name gives %v", err)
	}
	if err := forgetLink(st, "en7"); err != nil || linkNames(st) != "en0" {
		t.Errorf("%v, left: %s", err, linkNames(st))
	}
}

func TestSessionHoldsNoLogin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "session.json")
	want := session{Mode: "local", Host: "192.168.43.1", Port: 1080, LocalPort: 2080, PID: 1, EnginePID: 2, Engine: "/x", Since: time.Unix(1, 0).UTC(), NoLogin: true, Ready: true, Refused: true, Full: true}
	if err := want.write(path); err != nil {
		t.Fatal(err)
	}
	got, err := readSession(path)
	if err != nil || *got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	var fields map[string]any
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &fields)
	}
	if err != nil {
		t.Fatal(err)
	}
	// A new field belongs in this list only if everybody may read it.
	allowed := []string{"mode", "host", "port", "localPort", "pid", "enginePid", "engine", "since", "noLogin", "ready", "refused", "full"}
	for name := range fields {
		if !slices.Contains(allowed, name) {
			t.Errorf("the record has a field %q", name)
		}
	}
	if none, err := readSession(path + "x"); none != nil || err != nil {
		t.Errorf("a missing record gives %v, %v", none, err)
	}
}
