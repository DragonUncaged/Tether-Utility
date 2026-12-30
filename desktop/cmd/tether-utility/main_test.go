package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/netguard"
)

const pairing = `{"v":1,"t":"tether-utility","socks":{"h":"192.168.43.1","p":1081,"auth":{"user":"u","pass":"secret-pass"}}}`

func fakeInput(stdin string, env map[string]string) *input {
	return &input{
		in:      bufio.NewReader(strings.NewReader(stdin)),
		secret:  func(string) (string, error) { return "typed-secret", nil },
		getenv:  func(k string) string { return env[k] },
		gateway: func() net.IP { return net.IPv4(192, 168, 43, 1) },
		lookup: func(h string) ([]net.IP, error) {
			if h == "phone.test" {
				return []net.IP{net.ParseIP("fe80::1"), net.IPv4(10, 0, 0, 7)}, nil
			}
			return nil, errors.New("no such host")
		},
	}
}

func TestResolve(t *testing.T) {
	full := phoneFlags{host: "192.168.43.1", port: 1080, user: "u"}
	for name, c := range map[string]struct {
		flags    phoneFlags
		stdin    string
		env      map[string]string
		terminal bool
		want     phone  // on success
		err      string // part of the message otherwise
	}{
		"password from the environment": {flags: full, env: map[string]string{"TETHER_PASSWORD": "p"},
			want: phone{"192.168.43.1", 1080, socks5.Auth{User: "u", Pass: "p"}}},
		"password from a pipe": {flags: full, stdin: "p w\r\n",
			want: phone{"192.168.43.1", 1080, socks5.Auth{User: "u", Pass: "p w"}}},
		"password typed": {flags: full, terminal: true,
			want: phone{"192.168.43.1", 1080, socks5.Auth{User: "u", Pass: "typed-secret"}}},
		"everything typed": {flags: phoneFlags{port: 1080}, terminal: true, stdin: "\n1082\nu\n",
			want: phone{"192.168.43.1", 1082, socks5.Auth{User: "u", Pass: "typed-secret"}}},
		"a host name": {flags: phoneFlags{host: "phone.test", port: 1, user: "u"}, stdin: "p",
			want: phone{"10.0.0.7", 1, socks5.Auth{User: "u", Pass: "p"}}},
		"pairing text from a pipe": {flags: phoneFlags{qr: true, port: 1080}, stdin: pairing + "\n",
			want: phone{"192.168.43.1", 1081, socks5.Auth{User: "u", Pass: "secret-pass"}}},
		"pairing text from the environment": {flags: phoneFlags{port: 1080}, env: map[string]string{"TETHER_QR": pairing},
			want: phone{"192.168.43.1", 1081, socks5.Auth{User: "u", Pass: "secret-pass"}}},

		"no host":             {flags: phoneFlags{port: 1080, user: "u"}, stdin: "p", err: "--host is missing"},
		"no user":             {flags: phoneFlags{port: 1080, host: "1.2.3.4"}, stdin: "p", err: "--user is missing"},
		"no password":         {flags: full, err: "no password given"},
		"both ways":           {flags: phoneFlags{qr: true, host: "1.2.3.4", port: 1080}, err: "not both"},
		"port out of range":   {flags: phoneFlags{host: "1.2.3.4", port: 70000, user: "u"}, stdin: "p", err: "70000"},
		"port is a word":      {flags: phoneFlags{port: 1080}, terminal: true, stdin: "1.2.3.4\nhttp\n", err: "not a port"},
		"unknown host":        {flags: phoneFlags{host: "nope", port: 1080, user: "u"}, stdin: "p", err: "nope"},
		"just a Wi-Fi QR":     {flags: phoneFlags{qr: true, port: 1080}, stdin: "WIFI:S:x;T:WPA;P:y;;", err: "not the pairing text"},
		"damaged pairing":     {flags: phoneFlags{qr: true, port: 1080}, stdin: pairing[:50], err: ""},
		"overlong pairing":    {flags: phoneFlags{qr: true, port: 1080}, stdin: pairing + strings.Repeat("x", 5000), err: ""},
		"password over limit": {flags: full, stdin: strings.Repeat("p", 256), err: ""},
	} {
		t.Run(name, func(t *testing.T) {
			in := fakeInput(c.stdin, c.env)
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
	code := run(args)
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

func TestCommands(t *testing.T) {
	t.Setenv("TETHER_STATE_DIR", t.TempDir())
	t.Setenv("TETHER_CACHE_DIR", t.TempDir())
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
		"qr":                 {[]string{"qr"}, pairing, exitOK, `"192.168.43.1"`},
		"not a pairing text": {[]string{"qr"}, "192.168.43.1:1080", exitFailed, "no proxy password"},
		"config":             {[]string{"config", "--host", "192.168.43.1"}, "", exitOK, `"192.168.43.1/32"`},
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

// Somebody will put the password at the end of the line. Do not repeat it.
func TestExtraArgumentIsNotEchoed(t *testing.T) {
	code, out := capture(t, "", "connect", "--host", "192.168.43.1", "hunter2")
	if code != exitUsage || strings.Contains(out, "hunter2") {
		t.Errorf("exit %d: %s", code, out)
	}
}

func TestDamagedState(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETHER_STATE_DIR", dir)
	t.Setenv("TETHER_CACHE_DIR", t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "network-restore.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"status", "restore"} {
		if code, out := capture(t, "", cmd); code == exitOK || !strings.Contains(out, "damaged") {
			t.Errorf("%s: exit %d: %s", cmd, code, out)
		}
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
	want := session{Mode: "local", Host: "192.168.43.1", Port: 1080, LocalPort: 2080, PID: 1, EnginePID: 2, Engine: "/x", Since: time.Unix(1, 0).UTC()}
	if err := want.write(path); err != nil {
		t.Fatal(err)
	}
	got, err := readSession(path)
	if err != nil || *got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	b, _ := json.Marshal(want)
	for _, word := range []string{"user", "pass", "auth"} {
		if strings.Contains(strings.ToLower(string(b)), word) {
			t.Errorf("the record has a field about %q: %s", word, b)
		}
	}
	if none, err := readSession(path + "x"); none != nil || err != nil {
		t.Errorf("a missing record gives %v, %v", none, err)
	}
}
