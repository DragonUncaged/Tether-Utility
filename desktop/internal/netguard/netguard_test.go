package netguard

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const tunnelDNS = "172.19.0.2"

func TestStoreNeverOverwrites(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "dir", "state.json")}
	if st, err := s.Pending(); st != nil || err != nil {
		t.Fatalf("empty store: %v, %v", st, err)
	}
	want := newState(runtime.GOOS)
	want.Links = []Link{{Name: "wlan0", DNS: []string{"192.0.2.1"}, IPv6: "0"}}
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(newState(runtime.GOOS)); !errors.Is(err, ErrPending) {
		t.Fatalf("second Save = %v", err)
	}
	got, err := s.Pending()
	if err != nil || !reflect.DeepEqual(*got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if left, _ := os.ReadDir(filepath.Dir(s.Path)); len(left) != 1 {
		t.Errorf("left behind %v", left)
	}
	for range 2 {
		if err := s.Clear(); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Save(want); err != nil {
		t.Fatalf("Save after Clear: %v", err)
	}
}

func TestStoreReportsDamage(t *testing.T) {
	other := newState("plan9")
	b, _ := json.Marshal(other)
	for name, content := range map[string]string{"cut off": `{"version":1,`, "empty": "", "newer": `{"version":99}`, "other system": string(b)} {
		s := &Store{Path: filepath.Join(t.TempDir(), "state.json")}
		if err := os.WriteFile(s.Path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if st, err := s.Pending(); err == nil {
			t.Errorf("%s: read as %+v", name, st)
		}
		if err := s.Save(newState(runtime.GOOS)); !errors.Is(err, ErrPending) {
			t.Errorf("%s: Save = %v, the damaged file must stay", name, err)
		}
	}
}

// ---- Linux: real files under a temporary root, and a fake ip command

type fakeLinux struct {
	*linuxGuard
	addrs, routes []string
	rules         []string // numbers of the policy routing rules
}

func newLinux(t *testing.T, resolv string) *fakeLinux {
	if runtime.GOOS == "windows" {
		t.Skip("uses symbolic links and Unix file modes")
	}
	root := t.TempDir()
	f := &fakeLinux{
		addrs:  []string{"fd00::5/64"},
		routes: []string{"default via fd00::1 proto static metric 1024 pref medium"},
	}
	for path, content := range map[string]string{
		"proc/sys/net/ipv6/conf/wlan0/disable_ipv6": "0\n",
		"proc/sys/net/ipv6/conf/eth0/disable_ipv6":  "1\n",
		"proc/sys/kernel/random/boot_id":            "boot-1\n",
		"etc/resolv.conf":                           resolv,
	} {
		p := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f.linuxGuard = &linuxGuard{root: root, run: f.exec}
	return f
}

func (f *fakeLinux) exec(name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	switch {
	case strings.HasPrefix(cmd, "ip -6 -o addr show dev wlan0"):
		out := "3: wlan0    inet6 2001:db8::9/64 scope global dynamic mngtmpaddr \\       valid_lft 100sec\n"
		for _, a := range f.addrs {
			out += "3: wlan0    inet6 " + a + " scope global \\       valid_lft forever preferred_lft forever\n"
		}
		return out, nil
	case strings.HasPrefix(cmd, "ip -6 route show dev wlan0"):
		return "fe80::/64 proto kernel metric 256 pref medium\ndefault via fe80::1 proto ra metric 1024 expires 1700sec pref medium\n" +
			strings.Join(f.routes, "\n") + "\n", nil
	case cmd == "ip -4 rule show" || cmd == "ip -6 rule show":
		return strings.Join(f.rules, ":\tfrom all lookup 7265\n") + ":\tfrom all lookup main\n", nil
	case strings.Contains(cmd, " rule del pref "):
		i := slices.Index(f.rules, args[4])
		if i < 0 {
			return "", errors.New("no such rule")
		}
		f.rules = slices.Delete(f.rules, i, i+1)
		return "", nil
	case strings.HasPrefix(cmd, "ip -6 addr replace "):
		f.addrs = append(f.addrs, args[3])
		return "", nil
	case strings.HasPrefix(cmd, "ip -6 route replace "):
		f.routes = append(f.routes, strings.TrimSuffix(strings.Join(args[3:], " "), " dev wlan0"))
		return "", nil
	}
	return "", fmt.Errorf("%s: not found", name)
}

func (f *fakeLinux) apply(t *testing.T, st State) {
	t.Helper()
	if err := f.Apply(st, tunnelDNS); err != nil {
		t.Fatal(err)
	}
	f.addrs, f.routes = nil, nil                                             // what the kernel does when IPv6 goes off
	f.rules = []string{"0", "7265", "7266", "7266", "7284", "7285", "32766"} // left by a killed engine
}

func (f *fakeLinux) file(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.root, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func snapshot(t *testing.T, g Guard, ifaces ...string) State {
	t.Helper()
	st, err := g.Snapshot(ifaces)
	if err != nil {
		t.Fatal(err)
	}
	// What is restored is what came back from disk, so send it through JSON.
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var back State
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	return back
}

func TestLinuxRoundTrip(t *testing.T) {
	const original = "# by hand\nsearch example.test\nnameserver 192.0.2.53\n"
	f := newLinux(t, original)
	addrs, routes := slices.Clone(f.addrs), slices.Clone(f.routes)
	st := snapshot(t, f, "wlan0", "eth0")
	f.apply(t, st)
	if got := f.file(t, "etc/resolv.conf"); !strings.Contains(got, "nameserver "+tunnelDNS+"\n") || strings.Contains(got, "192.0.2.53") {
		t.Errorf("resolv.conf while connected:\n%s", got)
	}
	if got := f.file(t, "proc/sys/net/ipv6/conf/wlan0/disable_ipv6"); got != "1" {
		t.Errorf("IPv6 is still on: %q", got)
	}
	if _, err := f.Snapshot([]string{"wlan0"}); err == nil {
		t.Error("our own settings were accepted as the original ones")
	}
	for range 2 { // repeating a restore is safe
		if err := f.Restore(st); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.file(t, "etc/resolv.conf"); got != original {
		t.Errorf("resolv.conf after restore:\n%s", got)
	}
	if a, b := f.file(t, "proc/sys/net/ipv6/conf/wlan0/disable_ipv6"), f.file(t, "proc/sys/net/ipv6/conf/eth0/disable_ipv6"); a != "0" || b != "1" {
		t.Errorf("disable_ipv6 = %q and %q, want 0 and the original 1", a, b)
	}
	if want := []string{"0", "7285", "32766"}; !slices.Equal(f.rules, want) {
		t.Errorf("routing rules %v, want %v", f.rules, want)
	}
	if !slices.Contains(f.addrs, addrs[0]) || !slices.Contains(f.routes, routes[0]) {
		t.Errorf("static IPv6 is lost: %v, %v", f.addrs, f.routes)
	}
}

func TestLinuxResolvConfLink(t *testing.T) {
	f := newLinux(t, "")
	target := filepath.Join(f.root, "run-resolv.conf")
	link := filepath.Join(f.root, "etc/resolv.conf")
	if err := errors.Join(os.WriteFile(target, []byte("nameserver 192.0.2.53\n"), 0o644), os.Remove(link), os.Symlink(target, link)); err != nil {
		t.Fatal(err)
	}
	st := snapshot(t, f, "wlan0")
	f.apply(t, st)
	if got := f.file(t, "run-resolv.conf"); got != "nameserver 192.0.2.53\n" {
		t.Errorf("wrote through the link: %q", got)
	}
	if err := f.Restore(st); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(link); err != nil || got != target {
		t.Errorf("link = %q, %v", got, err)
	}
}

func TestLinuxLeavesResolvedAlone(t *testing.T) {
	f := newLinux(t, "nameserver 127.0.0.53\n")
	st := snapshot(t, f, "wlan0")
	if st.ResolvConf != nil {
		t.Fatal("systemd-resolved was not recognised")
	}
	f.apply(t, st)
	if got := f.file(t, "etc/resolv.conf"); got != "nameserver 127.0.0.53\n" {
		t.Errorf("resolv.conf = %q", got)
	}
}

func TestLinuxAfterRestart(t *testing.T) {
	f := newLinux(t, "nameserver 192.0.2.53\n")
	st := snapshot(t, f, "wlan0", "eth0")
	f.apply(t, st)
	// The computer restarted somewhere else: the network manager wrote a new
	// resolv.conf, and one interface no longer exists.
	newer := "nameserver 198.51.100.1\n"
	if err := errors.Join(
		os.WriteFile(filepath.Join(f.root, "etc/resolv.conf"), []byte(newer), 0o644),
		os.WriteFile(filepath.Join(f.root, "proc/sys/kernel/random/boot_id"), []byte("boot-2"), 0o644),
		os.RemoveAll(filepath.Join(f.root, "proc/sys/net/ipv6/conf/eth0")),
	); err != nil {
		t.Fatal(err)
	}
	if err := f.Restore(st); err != nil {
		t.Fatal(err)
	}
	if got := f.file(t, "etc/resolv.conf"); got != newer {
		t.Errorf("a newer resolv.conf was replaced by the old one: %q", got)
	}
	if len(f.addrs) != 0 {
		t.Errorf("old addresses were added after a restart: %v", f.addrs)
	}
}

func TestLinuxRestoreReportsFailure(t *testing.T) {
	f := newLinux(t, "nameserver 192.0.2.53\n")
	st := snapshot(t, f, "wlan0")
	f.apply(t, st)
	f.run = func(string, ...string) (string, error) { return "", nil } // claims success, does nothing
	if err := f.Restore(st); err == nil {
		t.Fatal("a restore that did not work was reported as done")
	}
}

func TestLinuxRejectsPathInName(t *testing.T) {
	f := newLinux(t, "")
	if _, err := f.Snapshot([]string{"../../etc"}); err == nil {
		t.Fatal("accepted")
	}
}

// ---- macOS: a fake networksetup that keeps state

type fakeMac struct {
	dns    string
	ipv6   []string // lines of -getinfo
	stuck  bool
	flushd int
}

const macServices = `An asterisk (*) denotes that a network service is disabled.
(1) USB LAN
(Hardware Port: USB LAN, Device: en7)

(*) Old Wi-Fi
(Hardware Port: Wi-Fi, Device: en0)

(2) Wi-Fi (home)
(Hardware Port: Wi-Fi, Device: en0)

(3) VPN
(Hardware Port: com.example.vpn, Device: )
`

func (f *fakeMac) run(name string, args ...string) (string, error) {
	if name != networksetup {
		f.flushd++
		return "", nil
	}
	if args[0] != "-listnetworkserviceorder" && args[1] != "Wi-Fi (home)" {
		return "", fmt.Errorf("unknown service %q", args[1])
	}
	switch args[0] {
	case "-listnetworkserviceorder":
		return macServices, nil
	case "-getdnsservers":
		if f.dns == "" {
			return "There aren't any DNS Servers set on Wi-Fi (home).\n", nil
		}
		return f.dns, nil
	case "-getinfo":
		return "DHCP Configuration\nIP address: 192.0.2.9\n" + strings.Join(f.ipv6, "\n") + "\n", nil
	}
	if f.stuck {
		return "", nil
	}
	switch args[0] {
	case "-setdnsservers":
		f.dns = strings.Join(args[2:], "\n") + "\n"
		if args[2] == "Empty" {
			f.dns = ""
		}
	case "-setv6off":
		f.ipv6 = []string{"IPv6: Off"}
	case "-setv6automatic":
		f.ipv6 = []string{"IPv6: Automatic", "IPv6 IP address: none", "IPv6 Router: none"}
	case "-setv6LinkLocal":
		f.ipv6 = []string{"IPv6 Link Local Address: fe80::9"}
	case "-setv6manual":
		f.ipv6 = []string{"IPv6: Manual", "IPv6 IP address: " + args[2], "IPv6 Router: " + args[4], "IPv6 Prefix Length: " + args[3]}
	default:
		return "", fmt.Errorf("unexpected %v", args)
	}
	return "", nil
}

func TestMacRoundTrip(t *testing.T) {
	for name, orig := range map[string]fakeMac{
		"automatic":  {ipv6: []string{"IPv6: Automatic", "IPv6 IP address: none", "IPv6 Router: none"}},
		"own DNS":    {dns: "192.0.2.53\n2001:db8::53\n", ipv6: []string{"IPv6: Off"}},
		"link-local": {ipv6: []string{"IPv6 Link Local Address: fe80::9"}},
		"manual":     {ipv6: []string{"IPv6: Manual", "IPv6 IP address: 2001:db8::9", "IPv6 Router: 2001:db8::1", "IPv6 Prefix Length: 64"}},
	} {
		f := orig
		g := &macGuard{run: f.run}
		st := snapshot(t, g, "en0", "lo0")
		if len(st.Links) != 1 || st.Links[0].Service != "Wi-Fi (home)" {
			t.Fatalf("%s: links = %+v", name, st.Links)
		}
		if err := g.Apply(st, tunnelDNS); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if f.dns != tunnelDNS+"\n" || f.ipv6[0] != "IPv6: Off" || f.flushd == 0 {
			t.Errorf("%s: while connected: %+v", name, f)
		}
		for range 2 {
			if err := g.Restore(st); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if f.dns != orig.dns || !reflect.DeepEqual(f.ipv6, orig.ipv6) {
			t.Errorf("%s: after restore: %+v, want %+v", name, f, orig)
		}
	}
}

func TestMacRenamedService(t *testing.T) {
	f := fakeMac{dns: tunnelDNS + "\n", ipv6: []string{"IPv6: Off"}}
	g := &macGuard{run: f.run}
	st := newState("darwin")
	st.Links = []Link{{Name: "en0", Service: "Old name", IPv6: "automatic"}}
	if err := g.Restore(st); err != nil || f.dns != "" || f.ipv6[0] != "IPv6: Automatic" {
		t.Errorf("err = %v, settings = %+v", err, f)
	}
	st.Links[0].Name = "en9"
	if g.Restore(st) == nil {
		t.Error("restoring a service that is gone was reported as done")
	}
}

func TestMacProblems(t *testing.T) {
	f := fakeMac{ipv6: []string{"IPv6: Automatic"}}
	g := &macGuard{run: f.run}
	st := snapshot(t, g, "en0")
	f.stuck = true
	if g.Apply(st, tunnelDNS) == nil {
		t.Error("a change that did not happen was reported as done")
	}
	if _, err := g.Snapshot([]string{"utun3"}); err == nil {
		t.Error("an interface without a service was accepted")
	}
	f.ipv6 = []string{"IPv6: Surprise"}
	if _, err := g.Snapshot([]string{"en0"}); err == nil {
		t.Error("an unknown IPv6 setting was accepted; it could not be restored")
	}
}

// ---- Windows: a fake PowerShell that understands the statements we send

type fakeWindows struct {
	name, dns, ipv6 string
	stuck, gone     bool
}

var setServers = regexp.MustCompile(`-ServerAddresses @\(([^)]*)\)`)

func (f *fakeWindows) run(_ string, args ...string) (string, error) {
	script := args[len(args)-1]
	if strings.Contains(script, "ConvertTo-Json") {
		if f.gone {
			return "[]\r\n", nil
		}
		b, _ := json.Marshal([]map[string]string{{"name": f.name, "guid": "{G}", "dns": f.dns, "ipv6": f.ipv6}})
		return string(b) + "\r\n", nil
	}
	if f.stuck {
		return "", nil
	}
	if strings.Contains(script, "source=dhcp") {
		f.dns = ""
	}
	if m := setServers.FindStringSubmatch(script); m != nil {
		f.dns = strings.ReplaceAll(m[1], "'", "")
	}
	if strings.Contains(script, "Disable-NetAdapterBinding") {
		f.ipv6 = "False"
	} else if strings.Contains(script, "Enable-NetAdapterBinding") {
		f.ipv6 = "True"
	}
	return "", nil
}

func TestWindowsRoundTrip(t *testing.T) {
	for _, orig := range []fakeWindows{
		{name: "Wi-Fi", ipv6: "True"},
		{name: "Bob's [5G]", dns: "192.0.2.53,192.0.2.54", ipv6: "False"},
	} {
		f := orig
		g := &windowsGuard{run: f.run}
		st := snapshot(t, g, orig.name)
		if err := g.Apply(st, tunnelDNS); err != nil {
			t.Fatal(err)
		}
		if f.dns != tunnelDNS || f.ipv6 != "False" {
			t.Errorf("while connected: %+v", f)
		}
		f.name = "renamed"
		if err := g.Restore(st); err != nil {
			t.Fatal(err)
		}
		if f.dns != orig.dns || f.ipv6 != orig.ipv6 {
			t.Errorf("after restore: %+v, want %+v", f, orig)
		}
		f.stuck = true
		if g.Apply(st, tunnelDNS) == nil {
			t.Error("a change that did not happen was reported as done")
		}
		f.gone = true
		if g.Restore(st) == nil {
			t.Error("restoring a missing adapter was reported as done")
		}
	}
}

func TestPSQuote(t *testing.T) {
	for in, want := range map[string]string{
		"Wi-Fi":            "'Wi-Fi'",
		"Bob's":            "'Bob''s'",
		"a\u2019; rm x":    "'a\u2019\u2019; rm x'",
		"$(calc) `n \"q\"": "'$(calc) `n \"q\"'",
	} {
		if got := psQuote(in); got != want {
			t.Errorf("psQuote(%q) = %s, want %s", in, got, want)
		}
	}
}
