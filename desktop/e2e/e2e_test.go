// Package e2e runs the real command with the real engine against a stand-in for
// the phone (internal/socks5test). These tests start programs, use the network
// and, in tunnel mode, change the computer's settings. So they only run when
// asked to:
//
//	TETHER_E2E=local  go test ./e2e   any computer, changes no settings
//	TETHER_E2E=tunnel go test ./e2e   only on a disposable machine, as admin
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/engine"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/proc"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5test"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/testdir"
)

const (
	exitOK          = 0
	exitFailed      = 1
	exitNotRestored = 3
)

// cli is the built command; cacheDir keeps the engine between tests.
var cli, cacheDir string

func TestMain(m *testing.M) {
	if self, err := os.Executable(); err == nil && filepath.Base(self) == "tether-utility.exe" {
		os.Exit(playProgram(self, os.Args[1:]))
	}
	if role := os.Getenv("TETHER_E2E_ROLE"); role != "" {
		playRole(role)
		return
	}
	os.Exit(func() int {
		if os.Getenv("TETHER_E2E") == "" {
			return m.Run()
		}
		dir, err := testdir.Make()
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(dir)
		cli = filepath.Join(dir, "tether-utility")
		if runtime.GOOS == "windows" {
			cli += ".exe"
		}
		if prebuilt := os.Getenv("TETHER_E2E_CLI"); prebuilt != "" {
			cli = prebuilt
		} else if out, err := exec.Command("go", "build", "-o", cli, "../cmd/tether-utility").CombinedOutput(); err != nil {
			panic(fmt.Sprintf("%v: %s", err, out))
		}
		cacheDir = os.Getenv("TETHER_E2E_CACHE")
		if cacheDir == "" {
			cacheDir = filepath.Join(dir, "cache")
		}
		return m.Run()
	}())
}

func need(t *testing.T, kind string) {
	t.Helper()
	if os.Getenv("TETHER_E2E") != kind {
		t.Skipf("set TETHER_E2E=%s to run this", kind)
	}
}

// command is one run of the CLI.
type command struct {
	t    *testing.T
	cmd  *exec.Cmd
	done chan struct{}

	mu  sync.Mutex
	out bytes.Buffer
}

func (c *command) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.out.Write(p)
}

func (c *command) output() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.out.String()
}

func start(t *testing.T, env []string, args ...string) *command {
	t.Helper()
	return launch(t, env, exec.Command(cli, args...))
}

func launch(t *testing.T, env []string, cmd *exec.Cmd) *command {
	t.Helper()
	ownGroup(cmd)
	return launchPrepared(t, env, cmd)
}

func launchPrepared(t *testing.T, env []string, cmd *exec.Cmd) *command {
	t.Helper()
	c := &command{t: t, cmd: cmd, done: make(chan struct{})}
	c.cmd.Env = append(append(os.Environ(), "TETHER_CACHE_DIR="+cacheDir), env...)
	c.cmd.Stdout, c.cmd.Stderr = c, c
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { c.cmd.Wait(); close(c.done) }()
	t.Cleanup(func() {
		select {
		case <-c.done:
		default:
			interrupt(c.cmd.Process)
			select {
			case <-c.done:
			case <-time.After(20 * time.Second):
				c.cmd.Process.Kill()
			}
		}
		if t.Failed() {
			t.Logf("output of %q:\n%s", cmd.Args, c.output())
		}
	})
	return c
}

// waitFor returns once the output contains text.
func (c *command) waitFor(text string, timeout time.Duration) {
	c.t.Helper()
	deadline := time.Now().Add(timeout)
	for !strings.Contains(c.output(), text) {
		select {
		case <-c.done:
			if strings.Contains(c.output(), text) {
				return
			}
			c.t.Fatalf("the command ended with %d before it printed %q", c.cmd.ProcessState.ExitCode(), text)
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("the command did not print %q within %v", text, timeout)
		}
	}
}

func (c *command) exitCode() int {
	c.t.Helper()
	select {
	case <-c.done:
	case <-time.After(60 * time.Second):
		c.t.Fatal("the command did not end")
	}
	return c.cmd.ProcessState.ExitCode()
}

// run runs a command to its end and checks the exit code.
func run(t *testing.T, want int, env []string, args ...string) string {
	t.Helper()
	c := start(t, env, args...)
	if got := c.exitCode(); got != want {
		t.Fatalf("%q ended with %d, want %d:\n%s", args, got, want, c.output())
	}
	return c.output()
}

func eventually(t *testing.T, what string, timeout time.Duration, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(timeout); !ok(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not happen within %v", what, timeout)
		}
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func get(client *http.Client, url string) (string, error) {
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return strings.TrimSpace(string(b)), err
}

// checkNoPassword looks for the password where other users could see it.
func checkNoPassword(t *testing.T, dirs ...string) {
	t.Helper()
	ps := exec.Command("ps", "axww", "-o", "args")
	if runtime.GOOS == "windows" {
		ps = exec.Command("powershell", "-NoProfile", "-Command", "(Get-CimInstance Win32_Process).CommandLine")
	}
	out, err := ps.Output()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("tether-utility")) {
		t.Error("the process list does not even show the command")
	}
	if bytes.Contains(out, []byte(socks5test.Pass)) {
		t.Error("the password is visible in the process list")
	}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() || strings.HasPrefix(d.Name(), "sing-box") {
				return err
			}
			// The lock file is empty, and Windows lets nobody read it while it is locked.
			if info, err := os.Stat(path); err != nil || info.Size() == 0 {
				return err
			}
			b, err := os.ReadFile(path)
			if bytes.Contains(b, []byte(socks5test.Pass)) {
				t.Errorf("the password is in %s", path)
			}
			return err
		})
		if err != nil {
			t.Error(err)
		}
	}
}

// lookEvery is how long the command may take to notice a change of the phone. It
// looks once a minute, and again after 5 seconds without an answer.
const lookEvery = 90 * time.Second

// readEnginePID finds the running engine through the command's own record.
func readEnginePID(t *testing.T, pattern string) *os.Process {
	t.Helper()
	files, _ := filepath.Glob(pattern)
	for _, f := range files {
		var record struct{ EnginePID int }
		b, err := os.ReadFile(f)
		if err == nil {
			err = json.Unmarshal(b, &record)
		}
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if record.EnginePID > 0 {
			p, err := os.FindProcess(record.EnginePID)
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
	}
	t.Fatalf("no engine recorded in %s", pattern)
	return nil
}

// TestConfigs has the pinned engine check every kind of config we can produce,
// for all three systems.
func TestConfigs(t *testing.T) {
	need(t, "local")
	f := &engine.Fetcher{Dir: filepath.Join(cacheDir, "engine")}
	bin, err := f.Ensure(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []engine.Mode{engine.ModeTunnel, engine.ModeLocal} {
		for _, platform := range []string{"linux", "darwin", "windows"} {
			for _, uplink := range []string{"", "wlan0"} {
				for _, auth := range []socks5.Auth{{}, {User: "user", Pass: `pa"ss\`}} {
					cfg, err := engine.Build(engine.Options{
						Host: "192.168.43.1", Port: 1080, Auth: auth,
						Mode: mode, Platform: platform, LocalPort: 2080, Uplink: uplink,
					})
					if err == nil {
						err = engine.Check(t.Context(), bin, cfg)
					}
					if err != nil {
						t.Errorf("%s, %s, uplink %q, user %q: %v", mode, platform, uplink, auth.User, err)
					}
				}
			}
		}
	}
	if engine.Check(t.Context(), bin, []byte(`{"inbounds":[{"type":"nonsense"}]}`)) == nil {
		t.Error("the engine accepted nonsense, so the checks above prove nothing")
	}
	if out, err := exec.Command(bin, "version").Output(); err != nil || !strings.Contains(string(out), engine.Version) {
		t.Errorf("engine is %q (%v), pinned is %s", out, err, engine.Version)
	}
}

func TestLocal(t *testing.T) {
	need(t, "local")
	phone, err := socks5test.Start(socks5test.ModeOK)
	if err != nil {
		t.Fatal(err)
	}
	defer phone.Close()
	host, port := phone.HostPort()

	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "hello from the web") })
	plain, secure := httptest.NewServer(page), httptest.NewTLSServer(page)
	defer plain.Close()
	defer secure.Close()

	state := testdir.New(t)
	env := []string{"TETHER_PASSWORD=" + socks5test.Pass, "TETHER_STATE_DIR=" + state}
	sessions := filepath.Join(cacheDir, "sessions", "*.json")
	args := func(localPort int) []string {
		return []string{"connect", "--mode", "local", "--host", host, "--port", strconv.Itoa(port),
			"--user", socks5test.User, "--local-port", strconv.Itoa(localPort)}
	}
	connect := func(t *testing.T) (*command, int) {
		localPort := freePort(t)
		c := start(t, env, args(localPort)...)
		c.waitFor("Connected.", 3*time.Minute) // the first run downloads the engine
		return c, localPort
	}
	closed := func(localPort int) func() bool {
		return func() bool {
			c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(localPort)))
			if err == nil {
				c.Close()
			}
			return err != nil
		}
	}

	t.Run("pages load, and Ctrl-C ends it", func(t *testing.T) {
		c, localPort := connect(t)
		for _, scheme := range []string{"http", "socks5"} {
			proxy := &url.URL{Scheme: scheme, Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(localPort))}
			client := secure.Client()
			client.Timeout = 10 * time.Second
			client.Transport.(*http.Transport).Proxy = func(*http.Request) (*url.URL, error) { return proxy, nil }
			for _, target := range []string{plain.URL, secure.URL} {
				before := phone.Down.Load()
				got, err := get(client, target)
				if err != nil || got != "hello from the web" {
					t.Errorf("%s through %s: %q, %v", target, scheme, got, err)
				}
				client.CloseIdleConnections()
				eventually(t, "traffic through the phone", 5*time.Second, func() bool { return phone.Down.Load() > before })
			}
		}
		if out := run(t, exitOK, env, "status"); !strings.Contains(out, fmt.Sprintf("the proxy at 127.0.0.1:%d", localPort)) {
			t.Errorf("status says %q", out)
		}
		checkNoPassword(t, cacheDir, state)

		interrupt(c.cmd.Process)
		if code := c.exitCode(); code != exitOK {
			t.Errorf("Ctrl-C ended it with %d", code)
		}
		if !closed(localPort)() {
			t.Error("the port is still open")
		}
		if out := run(t, exitOK, env, "status"); !strings.Contains(out, "Not connected") {
			t.Errorf("status says %q", out)
		}
	})

	t.Run("a crash of the engine is reported", func(t *testing.T) {
		c, _ := connect(t)
		readEnginePID(t, sessions).Kill()
		if code := c.exitCode(); code != exitFailed || !strings.Contains(c.output(), "stopped unexpectedly") {
			t.Errorf("it ended with %d", code)
		}
	})

	t.Run("restore cleans up after a hard kill", func(t *testing.T) {
		c, localPort := connect(t)
		c.cmd.Process.Kill()
		c.exitCode()
		if runtime.GOOS == "darwin" {
			run(t, exitNotRestored, env, "status")
		}
		run(t, exitOK, env, "restore")
		eventually(t, "the engine's end", 10*time.Second, closed(localPort))
		run(t, exitOK, env, "status")
	})

	t.Run("a wrong password is refused", func(t *testing.T) {
		out := run(t, exitFailed, []string{"TETHER_PASSWORD=wrong", "TETHER_STATE_DIR=" + state}, args(freePort(t))...)
		if !strings.Contains(out, "refused the username or password") {
			t.Errorf("it says %q", out)
		}
	})

	t.Run("a phone that is not there is reported", func(t *testing.T) {
		out := run(t, exitFailed, env, "connect", "--mode", "local", "--host", host, "--port", strconv.Itoa(freePort(t)),
			"--user", socks5test.User)
		if !strings.Contains(out, "does not answer") {
			t.Errorf("it says %q", out)
		}
	})
}

// TestPhoneChanges waits for the command to notice by itself, which takes a minute.
// So the parts run side by side, each with folders of its own.
func TestPhoneChanges(t *testing.T) {
	need(t, "local")
	const host = "127.0.0.1"

	t.Run("status notices that the phone has gone", func(t *testing.T) {
		t.Parallel()
		state, cache := testdir.New(t), testdir.New(t)
		installEngine(t, filepath.Join(cache, "engine"))
		env := []string{"TETHER_STATE_DIR=" + state, "TETHER_CACHE_DIR=" + cache, "TETHER_PASSWORD=" + socks5test.Pass}
		phone, err := socks5test.Start(socks5test.ModeOK)
		if err != nil {
			t.Fatal(err)
		}
		defer phone.Close()
		_, port := phone.HostPort()
		local := strconv.Itoa(freePort(t))
		c := start(t, env, "connect", "--mode", "local", "--host", host, "--port", strconv.Itoa(port), "--user", socks5test.User, "--local-port", local)
		c.waitFor("Connected.", time.Minute)
		if out := run(t, exitOK, env, "status"); !strings.Contains(out, "Connected: the proxy at 127.0.0.1:"+local) {
			t.Errorf("status says %q", out)
		}
		phone.Close()
		if out := run(t, exitOK, env, "status"); strings.Contains(out, "Connected") || !strings.Contains(out, "does not answer") {
			t.Errorf("without the phone, status says %q", out)
		}
		// Sharing starts again, with another login, and then without one.
		again, err := socks5test.Listen(socks5test.Options{Addr: net.JoinHostPort(host, strconv.Itoa(port)), User: "new", Pass: "new"})
		if err != nil {
			t.Fatal(err)
		}
		defer again.Close()
		c.waitFor("different username or password", lookEvery)
		if out := run(t, exitOK, env, "status"); strings.Contains(out, "Connected") || !strings.Contains(out, "new username or password") {
			t.Errorf("with a new password, status says %q", out)
		}
		again.Close()
		none, err := socks5test.Listen(socks5test.Options{Addr: net.JoinHostPort(host, strconv.Itoa(port)), Mode: socks5test.ModeOpen})
		if err != nil {
			t.Fatal(err)
		}
		defer none.Close()
		if out := run(t, exitOK, env, "status"); strings.Contains(out, "Connected") || !strings.Contains(out, "no longer takes a login") {
			t.Errorf("without a login, status says %q", out)
		}
	})

	t.Run("a phone without a login", func(t *testing.T) {
		t.Parallel()
		state, cache := testdir.New(t), testdir.New(t)
		installEngine(t, filepath.Join(cache, "engine"))
		none := []string{"TETHER_STATE_DIR=" + state, "TETHER_CACHE_DIR=" + cache}
		env := append(none[:len(none):len(none)], "TETHER_PASSWORD="+socks5test.Pass) // for somebody who gives a login
		plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "hello from the web") }))
		defer plain.Close()
		phone, err := socks5test.Start(socks5test.ModeOpen)
		if err != nil {
			t.Fatal(err)
		}
		defer phone.Close()
		_, port := phone.HostPort()
		args := func(local int, more ...string) []string {
			return append([]string{"connect", "--mode", "local", "--host", host, "--port", strconv.Itoa(port), "--local-port", strconv.Itoa(local)}, more...)
		}
		local := freePort(t)
		c := start(t, none, args(local)...)
		c.waitFor("Connected.", time.Minute)
		proxy := &url.URL{Scheme: "socks5", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(local))}
		client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
			Proxy: func(*http.Request) (*url.URL, error) { return proxy, nil }, DisableKeepAlives: true}}
		if got, err := get(&client, plain.URL); err != nil || got != "hello from the web" {
			t.Errorf("a page: %q, %v", got, err)
		}
		if out := run(t, exitOK, none, "status"); !strings.Contains(out, "Connected: the proxy at") {
			t.Errorf("status says %q", out)
		}
		// Whoever gives a login anyway connects all the same.
		c = start(t, env, args(freePort(t), "--user", "somebody")...)
		c.waitFor("Connected.", time.Minute)
		// Sharing stops for a while. Then the phone wants a login.
		phone.Close()
		c.waitFor("The phone has stopped answering", lookEvery)
		again, err := socks5test.Listen(socks5test.Options{Addr: net.JoinHostPort(host, strconv.Itoa(port))})
		if err != nil {
			t.Fatal(err)
		}
		defer again.Close()
		c.waitFor("the phone now wants a login", 30*time.Second)
	})
}

// TestScript checks that tether.sh and tether.ps1 pass on arguments, input and
// exit codes. The pairing text goes in through standard input.
func TestScript(t *testing.T) {
	need(t, "local")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	script := []string{"sh", filepath.Join("..", "tether.sh")}
	if runtime.GOOS == "windows" {
		script = []string{"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", filepath.Join("..", "tether.ps1")}
	}
	pairing, err := os.Open("../../testdata/qr/from-phone.json")
	if err != nil {
		t.Fatal(err)
	}
	defer pairing.Close()
	cmd := exec.CommandContext(ctx, script[0], append(script[1:], "qr")...)
	cmd.Stdin = pairing
	var got struct {
		Socks struct {
			H    string
			P    int
			Auth struct{ User, Pass string }
		}
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		err = json.Unmarshal(out, &got)
	}
	if s := got.Socks; err != nil || s.H != "192.168.43.1" || s.P != 1080 || s.Auth.Pass != "(hidden)" {
		t.Errorf("%v: %s\n%s", err, out, stderr.String())
	}
	if all := string(out) + stderr.String(); strings.Contains(all, "Ex4mple") {
		t.Errorf("a password was printed: %s", all)
	}
	cmd = exec.CommandContext(ctx, script[0], append(script[1:], "connect", "--mode", "nonsense")...)
	if out, _ := cmd.CombinedOutput(); cmd.ProcessState.ExitCode() != 2 {
		t.Errorf("exit code %d, want 2: %s", cmd.ProcessState.ExitCode(), out)
	}
	nobody := freePort(t)
	cmd = exec.CommandContext(ctx, script[0], append(script[1:], "connect", "--mode", "local", "--qr")...)
	cmd.Stdin = strings.NewReader(pairingText("127.0.0.1", nobody))
	if out, _ := cmd.CombinedOutput(); cmd.ProcessState.ExitCode() != exitFailed || !strings.Contains(string(out), fmt.Sprintf("Checking the phone at 127.0.0.1:%d", nobody)) {
		t.Errorf("connect with piped pairing text: exit code %d: %s", cmd.ProcessState.ExitCode(), out)
	}
}

func pairingText(host string, port int) string {
	return fmt.Sprintf(`{"v":1,"t":"tether-utility","name":"Zoë","socks":{"h":%q,"p":%d,"auth":{"user":%q,"pass":%q}}}`,
		host, port, socks5test.User, socks5test.Pass)
}

// TestPowerShellCtrlC checks that PowerShell lets the command finish after
// Ctrl-C when its input came through a pipe.
func TestPowerShellCtrlC(t *testing.T) {
	need(t, "local")
	shell, err := exec.LookPath("pwsh")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("needs PowerShell 7 on a system where a test can send Ctrl-C to it")
	}
	// Children inherit an ignored Ctrl-C, which scripts/test.sh would pass on.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)

	dir := testdir.New(t)
	for name, from := range map[string]string{"tether.ps1": filepath.Join("..", "tether.ps1"), "tether-utility.exe": cli} {
		b, err := os.ReadFile(from)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name), b, 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	phone, err := socks5test.Start(socks5test.ModeOK)
	if err != nil {
		t.Fatal(err)
	}
	defer phone.Close()
	host, port := phone.HostPort()
	env := []string{"TETHER_STATE_DIR=" + testdir.New(t)}
	for name, c := range map[string]struct {
		stdin string
		args  []string
	}{
		"pairing text": {pairingText(host, port), []string{"--qr"}},
		"password":     {socks5test.Pass + "\n", []string{"--host", host, "--port", strconv.Itoa(port), "--user", socks5test.User}},
	} {
		t.Run(name, func(t *testing.T) {
			args := append([]string{"-NoProfile", "-File", filepath.Join(dir, "tether.ps1"), "connect", "--mode", "local",
				"--local-port", strconv.Itoa(freePort(t))}, c.args...)
			cmd := exec.Command(shell, args...)
			cmd.Stdin = strings.NewReader(c.stdin)
			ps := launch(t, env, cmd)
			ps.waitFor("Connected.", 3*time.Minute)
			checkNoPassword(t)
			interruptGroup(cmd.Process)
			if code := ps.exitCode(); code != exitOK || !strings.Contains(ps.output(), "Disconnected.") {
				t.Errorf("Ctrl-C ended it with %d", code)
			}
		})
	}
}

// TestScriptOfTheDownload runs the scripts as people get them: without the source, in a
// folder with a space in its name that nobody can write to.
func TestScriptOfTheDownload(t *testing.T) {
	need(t, "local")
	name, program, shell := "tether.sh", "tether-utility", []string{"sh"}
	if runtime.GOOS == "windows" {
		name, program = "tether.ps1", "tether-utility.exe"
		shell = []string{"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File"}
	}
	dir := filepath.Join(testdir.New(t), "my downloads")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	add := func(name, from string) {
		t.Helper()
		b, err := os.ReadFile(from)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name), b, 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	script := func() (int, string) {
		cmd := exec.Command(shell[0], append(shell[1:], filepath.Join(dir, name), "help")...)
		out, _ := cmd.CombinedOutput()
		return cmd.ProcessState.ExitCode(), string(out)
	}

	add(name, filepath.Join("..", name))
	if code, out := script(); code != 1 || !strings.Contains(out, "/Tether-Utility/releases") || strings.Contains(out, "Go") {
		t.Errorf("without the program: exit %d, want 1 and the download page:\n%s", code, out)
	}
	// A copy of the code, on a computer without Go.
	module := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(module, []byte("module test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", withoutGo(t))
	if code, out := script(); code != 1 || !strings.Contains(out, "/Tether-Utility/releases") || !strings.Contains(out, "/docs/build.md#git-and-go") {
		t.Errorf("without Go: exit %d, want 1 and where to get it:\n%s", code, out)
	}
	if err := os.Remove(module); err != nil {
		t.Fatal(err)
	}
	add(program, cli)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	if code, out := script(); code != exitOK || !strings.HasPrefix(out, "Tether Utility:") {
		t.Errorf("exit %d, want the help text:\n%s", code, out)
	}
}

// withoutGo is a PATH that has what the scripts need, but no Go.
func withoutGo(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		var kept []string
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			if _, err := exec.LookPath(filepath.Join(dir, "go")); err != nil {
				kept = append(kept, dir)
			}
		}
		return strings.Join(kept, string(os.PathListSeparator))
	}
	// Go may be in the same folder as everything else, so take the tools one by one.
	bin := testdir.New(t)
	for _, tool := range []string{"sh", "dirname", "find", "id"} {
		path, err := exec.LookPath(tool)
		if err == nil {
			err = os.Symlink(path, filepath.Join(bin, tool))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

// playProgram stands in for the command, to see what tether.ps1 does with it.
func playProgram(self string, args []string) int {
	if len(args) > 0 && args[0] == "needs-admin" {
		return exitOK
	}
	b, err := json.Marshal(args)
	if err == nil {
		err = os.WriteFile(filepath.Join(filepath.Dir(self), "args.json"), b, 0o644)
	}
	if err != nil {
		return 1
	}
	return 7
}

// TestPowerShellAsksForAdminRights checks what arrives behind the admin prompt of
// Windows. Only a Windows that asks nobody shows the real one; elsewhere a function
// takes the place of Start-Process and starts the program without it.
func TestPowerShellAsksForAdminRights(t *testing.T) {
	need(t, "local")
	shell, err := exec.LookPath("pwsh")
	if runtime.GOOS == "windows" {
		shell, err = exec.LookPath("powershell")
	}
	if err != nil {
		t.Skip("needs PowerShell")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const noPrompt = `
function Start-Process($FilePath, $ArgumentList, $Verb, [switch]$Wait, [switch]$PassThru) {
    if ($Verb -ne 'RunAs') { throw 'it does not ask for admin rights' }
    Microsoft.PowerShell.Management\Start-Process -FilePath $FilePath -ArgumentList $ArgumentList -Wait:$Wait -PassThru:$PassThru
}
$script = Join-Path $PSScriptRoot 'tether.ps1'
if ($MyInvocation.ExpectingInput) { $input | & $script @args } else { & $script @args }
exit $LASTEXITCODE
`
	const refused = `
function Start-Process { throw 'The operation was canceled by the user.' }
& (Join-Path $PSScriptRoot 'tether.ps1') @args
exit $LASTEXITCODE
`
	dir := testdir.New(t)
	for name, from := range map[string]string{"tether.ps1": filepath.Join("..", "tether.ps1"), "tether-utility.exe": self} {
		b, err := os.ReadFile(from)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name), b, 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{"allowed.ps1": noPrompt, "refused.ps1": refused} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runScript := func(script, stdin string, env []string, args ...string) (int, string) {
		t.Helper()
		os.Remove(filepath.Join(dir, "args.json"))
		cmd := exec.Command(shell, append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(dir, script)}, args...)...)
		if stdin != "" {
			cmd.Stdin = strings.NewReader(stdin)
		}
		c := launch(t, env, cmd)
		return c.exitCode(), c.output()
	}
	arrived := func() []string {
		var args []string
		if b, err := os.ReadFile(filepath.Join(dir, "args.json")); err == nil {
			if err := json.Unmarshal(b, &args); err != nil {
				t.Error(err)
			}
		}
		return args
	}

	scripts := []string{"allowed.ps1"}
	if runtime.GOOS == "windows" && proc.IsAdmin() {
		scripts = append(scripts, "tether.ps1") // GitHub's Windows shows no prompt to an admin
	}
	args := []string{"connect", "--user", "Zoë and Bob", "--host", `C:\a folder\`, `say "hi"`, `\"`, `a\\b\\`, "$env:PATH; 'x'", "%PATH%"}
	for _, script := range scripts {
		code, out := runScript(script, "", nil, args...)
		if got, want := arrived(), append([]string{"own-window"}, args...); code != 7 || !slices.Equal(got, want) {
			t.Errorf("%s: exit %d, want 7; arrived: %q, want %q\n%s", script, code, got, want, out)
		}
		if !strings.Contains(out, "Windows asks for your permission") {
			t.Errorf("%s does not say why Windows asks:\n%s", script, out)
		}
	}
	for what, c := range map[string]struct {
		stdin string
		env   []string
	}{
		"a pipe":     {stdin: "a password\n"},
		"a variable": {env: []string{"TETHER_QR=text"}},
	} {
		code, out := runScript("allowed.ps1", c.stdin, c.env, "connect")
		if code != exitFailed || !strings.Contains(out, "cannot get past the admin prompt") || arrived() != nil {
			t.Errorf("with input from %s: exit %d, arrived: %q\n%s", what, code, arrived(), out)
		}
	}
	if code, out := runScript("refused.ps1", "", nil, "restore"); code != exitFailed || !strings.Contains(out, "nothing was changed: The operation was canceled") {
		t.Errorf("after a no: exit %d\n%s", code, out)
	}
}
