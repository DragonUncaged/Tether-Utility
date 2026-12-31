package e2e

import (
	"bufio"
	"context"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/engine"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5test"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/testdir"
)

// world is the network a tunnel test runs in.
type world struct {
	host string // the phone
	port int

	url      string      // a page to load
	viaPhone func() bool // loads a page and tells whether that came through the phone
	// settings describes everything the command may change, for comparing.
	settings func(t *testing.T) map[string]string

	// The rest needs a network made for the test, and is nil elsewhere.
	lose, regain map[string]func(t *testing.T)         // ways for the phone to disappear
	leaks        func() []string                       // packets that left on the normal connection since the last call
	udp          func(t *testing.T, msg string) string // sends msg to a server that repeats it, and returns the answer
	more         func(t *testing.T)                    // further checks while connected
	addRule      func(t *testing.T) (left func() bool) // makes a routing rule with a number the engine uses
	hotspot      func(t *testing.T) (leave func())     // makes a phone that wants no login the default gateway
}

func installEngine(t *testing.T, dir string) {
	t.Helper()
	cached, err := (&engine.Fetcher{Dir: filepath.Join(cacheDir, "engine")}).Ensure(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(cached)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "sing-box-"+engine.Version, filepath.Base(cached))
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, b, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestTunnel(t *testing.T) {
	need(t, "tunnel")
	state := testdir.New(t)
	installEngine(t, filepath.Join(state, "engine")) // the test's own internet has no downloads
	w := newWorld(t)
	env := []string{"TETHER_PASSWORD=" + socks5test.Pass, "TETHER_STATE_DIR=" + state}
	sessionFile := filepath.Join(state, "session.json")
	args := []string{"connect", "--host", w.host, "--port", strconv.Itoa(w.port), "--user", socks5test.User}

	page := func() error {
		client := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		_, err := get(&client, w.url)
		return err
	}
	connect := func(t *testing.T) *command {
		c := start(t, env, args...)
		c.waitFor("Connected.", 3*time.Minute)
		return c
	}
	before := w.settings(t)
	checkRestored := func(t *testing.T) {
		t.Helper()
		var now map[string]string
		for range 60 { // addresses and automatic routes take a moment
			if now = w.settings(t); maps.Equal(before, now) {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		if !maps.Equal(before, now) {
			for what := range before {
				if before[what] != now[what] {
					t.Errorf("%s\nbefore:\n%s\nnow:\n%s", what, before[what], now[what])
				}
			}
			t.FailNow()
		}
		if _, err := os.Stat(filepath.Join(state, "network-restore.json")); !os.IsNotExist(err) {
			t.Error("the saved settings are still there")
		}
		if err := page(); err != nil {
			t.Errorf("the normal connection does not work: %v", err)
		}
		if w.viaPhone() {
			t.Error("traffic still uses the phone")
		}
	}

	t.Run("everything uses the phone until Ctrl-C", func(t *testing.T) {
		c := connect(t)
		c.waitFor("A test page loaded through the phone.", 20*time.Second)
		if w.leaks != nil {
			w.leaks()
		}
		if err := page(); err != nil {
			t.Error(err)
		}
		if !w.viaPhone() {
			t.Error("the page did not come through the phone")
		}
		// The engine drops all connections when it sees the network change. Our own
		// changes must not cause that right after "Connected".
		dials := 0
		tr := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			dials++
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		}}
		defer tr.CloseIdleConnections()
		keep := http.Client{Timeout: 4 * time.Second, Transport: tr}
		for range 5 {
			if _, err := get(&keep, w.url); err != nil {
				t.Error(err)
			}
			time.Sleep(500 * time.Millisecond)
		}
		if dials != 1 {
			t.Errorf("an open connection was cut: %d connections instead of 1", dials)
		}
		if maps.Equal(before, w.settings(t)) {
			t.Error("no setting changed, so this test compares the wrong things")
		}
		if w.more != nil {
			w.more(t)
		}
		if out := run(t, exitOK, env, "status"); !strings.Contains(out, "the whole computer uses the phone") {
			t.Errorf("status says %q", out)
		}
		checkNoPassword(t, state, cacheDir)
		if out := run(t, exitFailed, env, args...); !strings.Contains(out, "still running") {
			t.Errorf("a second connect says %q", out)
		}
		if out := run(t, exitFailed, env, "restore"); !strings.Contains(out, "still running") {
			t.Errorf("restore says %q", out)
		}
		if w.leaks != nil {
			if l := w.leaks(); len(l) > 0 {
				t.Errorf("packets went around the phone: %v", l)
			}
		}
		interrupt(c.cmd.Process)
		if code := c.exitCode(); code != exitOK {
			t.Errorf("Ctrl-C ended it with %d", code)
		}
		checkRestored(t)
	})

	for name, lose := range w.lose {
		t.Run("no fallback when "+name, func(t *testing.T) {
			c := connect(t)
			w.leaks()
			lose(t)
			for range 3 {
				if page() == nil {
					t.Error("a page loaded without the phone")
				}
			}
			if got := w.udp(t, "lost"); strings.HasSuffix(got, ":lost") {
				t.Errorf("UDP got an answer without the phone: %q", got)
			}
			c.waitFor("The phone has stopped answering", 40*time.Second)
			if out := run(t, exitOK, env, "status"); strings.Contains(out, "Connected") || !strings.Contains(out, "does not answer") {
				t.Errorf("status says %q", out)
			}
			if l := w.leaks(); len(l) > 0 {
				t.Errorf("packets went around the phone: %v", l)
			}
			w.regain[name](t)
			c.waitFor("The phone is back.", 40*time.Second)
			eventually(t, "a page through the phone", 20*time.Second, func() bool { return page() == nil })
			if l := w.leaks(); len(l) > 0 {
				t.Errorf("packets went around the phone: %v", l)
			}
			interrupt(c.cmd.Process)
			if code := c.exitCode(); code != exitOK {
				t.Errorf("Ctrl-C ended it with %d", code)
			}
			checkRestored(t)
		})
	}

	// As in "connect | tee log", where Ctrl-C ends tee first, with a user who
	// keeps pressing it.
	t.Run("a closed pipe and more Ctrl-C do not stop the restoring", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(cli, args...)
		cmd.Env = append(os.Environ(), env...)
		cmd.Stdout, cmd.Stderr = w, w
		ownGroup(cmd)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		w.Close()
		sc := bufio.NewScanner(r)
		for sc.Scan() && !strings.HasPrefix(sc.Text(), "Connected.") {
		}
		r.Close()
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		for {
			interruptGroup(cmd.Process)
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("it ended with %v", err)
				}
				checkRestored(t)
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	})

	t.Run("an engine crash restores the settings", func(t *testing.T) {
		c := connect(t)
		readEnginePID(t, sessionFile).Kill()
		if code := c.exitCode(); code != exitFailed {
			t.Errorf("it ended with %d", code)
		}
		checkRestored(t)
	})

	t.Run("restore recovers from a hard kill", func(t *testing.T) {
		c := connect(t)
		c.cmd.Process.Kill()
		c.exitCode()
		if out := run(t, exitNotRestored, env, "status"); !strings.Contains(out, "did not end cleanly") {
			t.Errorf("status says %q", out)
		}
		if out := run(t, exitFailed, env, args...); !strings.Contains(out, `Run "restore" first`) {
			t.Errorf("connect says %q", out)
		}
		run(t, exitOK, env, "restore")
		checkRestored(t)
		if out := run(t, exitOK, env, "restore"); !strings.Contains(out, "Nothing to restore") {
			t.Errorf("a second restore says %q", out)
		}
	})

	t.Run("restore recovers when everything was killed", func(t *testing.T) {
		c := connect(t)
		killBoth(c.cmd.Process, readEnginePID(t, sessionFile))
		c.exitCode()
		run(t, exitNotRestored, env, "status")
		run(t, exitOK, env, "restore")
		checkRestored(t)
	})

	if w.addRule != nil {
		t.Run("restore keeps the routing rules of others", func(t *testing.T) {
			c := connect(t)
			left := w.addRule(t)
			killBoth(c.cmd.Process, readEnginePID(t, sessionFile))
			c.exitCode()
			run(t, exitOK, env, "restore")
			if !left() {
				t.Error("restore deleted the rule of another program")
			}
			checkRestored(t)
		})
		t.Run("a taken rule number changes nothing", func(t *testing.T) {
			left := w.addRule(t)
			if out := run(t, exitFailed, env, args...); !strings.Contains(out, "routing rule numbers") {
				t.Errorf("connect says %q", out)
			}
			if !left() {
				t.Error("connect deleted the rule of another program")
			}
			checkRestored(t)
		})
	}

	if w.hotspot != nil {
		t.Run("on a hotspot there is nothing to type", func(t *testing.T) {
			// The phone is on this network, but it is not the gateway.
			none := env[1:]
			if out := run(t, exitFailed, none, "connect"); !strings.Contains(out, "add --host 10.99.0.") {
				t.Errorf("away from the hotspot, connect says %q", out)
			}
			leave := w.hotspot(t)
			defer leave()
			on := w.settings(t)
			for _, args := range [][]string{{"connect"}, {"connect", "--mode", "local"}} {
				local := len(args) > 1
				c := start(t, none, args...)
				c.waitFor("It is this computer's gateway.", 20*time.Second)
				c.waitFor("Connected.", time.Minute)
				client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
				if local { // by address, because the phone of this test has no DNS
					client.Transport.(*http.Transport).Proxy = http.ProxyURL(&url.URL{Scheme: "socks5", Host: "127.0.0.1:2080"})
				} else {
					c.waitFor("A test page loaded through the phone.", 20*time.Second)
				}
				if got, err := get(&client, w.url); err != nil || got != "phone" {
					t.Errorf("%q: a page says %q, %v", args, got, err)
				}
				if out := run(t, exitOK, none, "status"); !strings.Contains(out, "Connected: ") {
					t.Errorf("status says %q", out)
				}
				if maps.Equal(on, w.settings(t)) != local {
					t.Errorf("%q: only whole-computer mode may change settings, and it has to", args)
				}
				interrupt(c.cmd.Process)
				if code := c.exitCode(); code != exitOK {
					t.Errorf("Ctrl-C ended it with %d", code)
				}
				eventually(t, "the same settings as before", 15*time.Second, func() bool { return maps.Equal(on, w.settings(t)) })
			}
			leave()
			checkRestored(t)
		})
	}

	t.Run("an open folder is refused", func(t *testing.T) {
		open := t.TempDir()
		if runtime.GOOS != "windows" {
			if err := os.Chmod(open, 0o777); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range []string{"TETHER_STATE_DIR=", "TETHER_CACHE_DIR="} {
			for _, args := range [][]string{args, {"status"}, {"restore"}} {
				if out := run(t, exitFailed, append(env[:len(env):len(env)], name+open), args...); !strings.Contains(out, "not safe to use with admin rights") {
					t.Errorf("%s with an open %s says %q", args[0], name, out)
				}
			}
		}
		if left, _ := os.ReadDir(open); len(left) > 0 {
			t.Errorf("something was written there: %v", left)
		}
		checkRestored(t)
	})

	t.Run("a wrong password changes nothing", func(t *testing.T) {
		run(t, exitFailed, []string{"TETHER_PASSWORD=wrong", "TETHER_STATE_DIR=" + state}, args...)
		checkRestored(t)
	})
}
