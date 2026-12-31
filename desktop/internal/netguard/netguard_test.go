package netguard

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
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
	rules         []string // policy routing rules, as "ip rule show" prints them
	srcTries      int      // how often a route with a source address is refused
}

var (
	otherRules  = []string{"0:\tfrom all lookup local", "7285:\tfrom all fwmark 0x1 lookup 99", "32766:\tfrom all lookup main"}
	engineRules = []string{ // what sing-box 1.14.12 leaves behind when it is killed
		"7265:\tfrom all to 172.19.0.0/30 lookup 7265",
		"7266:\tfrom all lookup 7265 suppress_prefixlength 0",
		"7267:\tnot from all dport 53 lookup main suppress_prefixlength 0",
		"7267:\tfrom all iif tether0 [detached] goto 7275",
		"7268:\tnot from all iif lo lookup 7265",
		"7268:\tfrom 172.19.0.0/30 iif lo lookup 7265",
		"7275:\tfrom all nop",
	}
)

func newLinux(t *testing.T, resolv string) *fakeLinux {
	if runtime.GOOS == "windows" {
		t.Skip("uses symbolic links and Unix file modes")
	}
	root := t.TempDir()
	f := &fakeLinux{
		addrs: []string{"fd00::5/64"},
		routes: []string{
			"default via fd00::1 proto static metric 1024 pref medium",
			"2001:db8:1::/48 via fd00::1 table 100 metric 50 pref medium",
		},
		rules: slices.Clone(otherRules),
	}
	for path, content := range map[string]string{
		"proc/sys/net/ipv6/conf/wlan0/disable_ipv6": "0\n",
		"proc/sys/net/ipv6/conf/eth0/disable_ipv6":  "1\n",
		"proc/sys/kernel/random/boot_id":            "boot-1\n",
		"sys/class/net/wlan0/ifindex":               "3\n",
		"sys/class/net/eth0/ifindex":                "2\n",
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
	case strings.HasPrefix(cmd, "ip -6 -o addr show dev wlan"):
		out := "3: wlan0    inet6 2001:db8::9/64 scope global dynamic mngtmpaddr \\       valid_lft 100sec\n"
		for _, a := range f.addrs {
			out += "3: wlan0    inet6 " + a + " scope global \\       valid_lft forever preferred_lft forever\n"
		}
		return out, nil
	case strings.HasPrefix(cmd, "ip -6 route show ") && strings.Contains(cmd, " dev wlan"):
		out := "fe80::/64 proto kernel metric 256 pref medium\ndefault via fe80::1 proto ra metric 1024 expires 1700sec pref medium\n" +
			"default proto ra metric 1024 pref medium\n\tnexthop via fe80::1 weight 1\n\tnexthop via fe80::2 weight 1\n" +
			"local fd00::5 table local proto kernel metric 0 pref medium\nmulticast ff00::/8 table local proto kernel metric 256 pref medium\n"
		for _, r := range f.routes {
			if strings.Contains(cmd, " table all ") || !strings.Contains(r, " table ") {
				out += r + "\n"
			}
		}
		return out, nil
	case cmd == "ip -4 rule show" || cmd == "ip -6 rule show":
		return strings.Join(f.rules, "\n") + "\n", nil
	case strings.Contains(cmd, " rule del pref "):
		i := slices.IndexFunc(f.rules, func(r string) bool {
			words := strings.Fields(strings.NewReplacer(":\t", " ", "[detached] ", "").Replace(r))
			// Like the real one, it deletes the first rule that has all it was given.
			return words[0] == args[4] && strings.HasPrefix(strings.Join(words, " ")+" ", strings.Join(args[4:], " ")+" ")
		})
		if i < 0 {
			return "", errors.New("no such rule")
		}
		f.rules = slices.Delete(f.rules, i, i+1)
		return "", nil
	case strings.HasPrefix(cmd, "ip -6 addr replace "):
		f.addrs = append(f.addrs, args[3])
		return "", nil
	case strings.HasPrefix(cmd, "ip -6 route replace "):
		if strings.Contains(cmd, " src ") && f.srcTries > 0 {
			f.srcTries--
			return "", errors.New("Error: Invalid source address.")
		}
		f.routes = append(f.routes, strings.Join(args[3:len(args)-2], " "))
		return "", nil
	}
	return "", fmt.Errorf("%s: not found", name)
}

func (f *fakeLinux) apply(t *testing.T, st State) {
	t.Helper()
	if err := f.Apply(st, tunnelDNS); err != nil {
		t.Fatal(err)
	}
	f.addrs, f.routes = nil, nil // what the kernel does when IPv6 goes off
	f.rules = slices.Concat(otherRules, engineRules)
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

// nameservers returns the DNS servers a resolv.conf really sets.
func nameservers(resolvConf string) []string {
	var servers []string
	for _, line := range strings.Split(resolvConf, "\n") {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "nameserver" {
			servers = append(servers, f[1])
		}
	}
	return servers
}

func TestLinuxRoundTrip(t *testing.T) {
	const original = "# by hand\nsearch example.test\nnameserver 192.0.2.53\n"
	f := newLinux(t, original)
	addrs, routes := slices.Clone(f.addrs), slices.Clone(f.routes)
	st := snapshot(t, f, "wlan0", "eth0")
	f.apply(t, st)
	if got := f.file(t, "etc/resolv.conf"); !slices.Equal(nameservers(got), []string{tunnelDNS}) {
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
	if !slices.Equal(f.rules, otherRules) {
		t.Errorf("routing rules %q, want %q", f.rules, otherRules)
	}
	for _, want := range slices.Concat(addrs, routes) {
		if !slices.Contains(slices.Concat(f.addrs, f.routes), want) {
			t.Errorf("static IPv6 is lost: %q", want)
		}
	}
}

func TestLinuxKeepsRulesOfOthers(t *testing.T) {
	f := newLinux(t, "")
	st := snapshot(t, f, "wlan0")
	f.apply(t, st)
	// Added while connected, with numbers the engine uses too.
	others := append(slices.Clone(otherRules), "7267:\tfrom 192.0.2.0/24 lookup main", "7270:\tfrom all fwmark 0x2 lookup 100")
	f.rules = slices.Concat(others, engineRules)
	if err := f.Restore(st); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.rules, others) {
		t.Errorf("routing rules %q, want %q", f.rules, others)
	}

	if _, err := f.Snapshot([]string{"wlan0"}); err == nil || !strings.Contains(err.Error(), "7267") {
		t.Errorf("rule numbers that are taken: %v", err)
	}
}

func TestLinuxRoutes(t *testing.T) {
	f := newLinux(t, "")
	defer func(d time.Duration) { addressCheck = d }(addressCheck)
	addressCheck = time.Millisecond
	src := "2001:db8:3::/48 src fd00::5 metric 1024 mtu 1400 pref medium"
	f.routes = append(f.routes, src+" linkdown")
	st := snapshot(t, f, "wlan0")
	f.apply(t, st)
	f.srcTries = 3 // the address is still being checked
	if err := f.Restore(st); err != nil || !slices.Contains(f.routes, src) {
		t.Errorf("%v, routes %q", err, f.routes)
	}
	for _, odd := range []string{
		"2001:db8:2::/48 table 100 metric 1024 pref medium\n\tnexthop via fd00::1 weight 1\n\tnexthop via fd00::2 weight 1",
		"2001:db8:4::/48 nhid 7 via fd00::1 metric 1024 pref medium",
		"2001:db8:5::/48 encap seg6 mode encap segs 1 metric 1024",
	} {
		f.routes = []string{odd}
		if _, err := f.Snapshot([]string{"wlan0"}); err == nil {
			t.Errorf("accepted a route it cannot restore: %q", odd)
		}
	}
}

// People choose no mode, so what stops connect on Linux may not send them to one.
func TestNoModeInSight(t *testing.T) {
	f := newLinux(t, "")
	stops := map[string]error{}
	f.rules = append(f.rules, "7270:\tfrom all fwmark 0x2 lookup 100")
	_, stops["routing rule numbers"] = f.Snapshot([]string{"wlan0"})
	f.rules = slices.Clone(otherRules)
	f.routes = []string{"2001:db8:4::/48 nhid 7 via fd00::1 metric 1024 pref medium"}
	_, stops["could not be restored afterwards"] = f.Snapshot([]string{"wlan0"})
	for want, err := range stops {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want an error with %q", err, want)
			continue
		}
		for _, word := range []string{"--mode", "--local-port", "tunnel"} {
			if strings.Contains(err.Error(), word) {
				t.Errorf("an error mentions %q: %v", word, err)
			}
		}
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
	f.rules = slices.Clone(engineRules) // of a connection somebody else has started
	if err := f.Restore(st); err != nil {
		t.Fatal(err)
	}
	if got := f.file(t, "etc/resolv.conf"); got != newer {
		t.Errorf("a newer resolv.conf was replaced by the old one: %q", got)
	}
	if got := f.file(t, "proc/sys/net/ipv6/conf/wlan0/disable_ipv6"); len(f.addrs) != 0 || got != "1" || !slices.Equal(f.rules, engineRules) {
		t.Errorf("the new start was changed: addresses %q, disable_ipv6 %q, rules %q", f.addrs, got, f.rules)
	}
}

func TestLinuxUnknownBoot(t *testing.T) {
	f := newLinux(t, "nameserver 192.0.2.53\n")
	st := snapshot(t, f, "wlan0")
	f.apply(t, st)
	during := f.file(t, "etc/resolv.conf")
	st.BootID = ""
	if err := f.Restore(st); err == nil {
		t.Error("restored without knowing whether the computer restarted")
	}
	if got := f.file(t, "proc/sys/net/ipv6/conf/wlan0/disable_ipv6"); got != "1" || f.file(t, "etc/resolv.conf") != during || !slices.Equal(f.rules, slices.Concat(otherRules, engineRules)) {
		t.Error("something was changed all the same")
	}
	if err := os.Remove(filepath.Join(f.root, "proc/sys/kernel/random/boot_id")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Snapshot([]string{"wlan0"}); err == nil {
		t.Error("saved settings that could not be restored")
	}
}

func TestLinuxOtherAdapterWithTheName(t *testing.T) {
	f := newLinux(t, "")
	st := snapshot(t, f, "wlan0")
	f.apply(t, st)
	// The adapter got another name, and a second one took the old name.
	for path, content := range map[string]string{
		"sys/class/net/wlan0/ifindex": "9\n", "sys/class/net/wlan1/ifindex": "3\n",
		"proc/sys/net/ipv6/conf/wlan0/disable_ipv6": "1\n", "proc/sys/net/ipv6/conf/wlan1/disable_ipv6": "1\n",
	} {
		p := filepath.Join(f.root, path)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(content), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Restore(st); err != nil {
		t.Fatal(err)
	}
	if a, b := f.file(t, "proc/sys/net/ipv6/conf/wlan0/disable_ipv6"), f.file(t, "proc/sys/net/ipv6/conf/wlan1/disable_ipv6"); a != "1\n" || b != "0" {
		t.Errorf("disable_ipv6 is %q on the other adapter and %q on ours", a, b)
	}
	st.Links[0].Index = 0
	if err := f.Restore(st); err == nil {
		t.Error("restored an adapter it cannot identify")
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
	order string // the answer to -listnetworkserviceorder; default macServices
	dns   string
	ipv6  []string // lines of -getinfo
	name  string   // the service these belong to; default "Wi-Fi (home)"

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
	if args[0] == "-listnetworkserviceorder" {
		return cmp.Or(f.order, macServices), nil
	}
	if args[1] != cmp.Or(f.name, "Wi-Fi (home)") {
		return "", fmt.Errorf("changed or asked about the wrong service %q", args[1])
	}
	switch args[0] {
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
	st := newState("darwin")
	st.Links = []Link{{Name: "en0", Service: "Wi-Fi", IPv6: "automatic"}}
	const (
		renamed = "(1) Home\n(Hardware Port: Wi-Fi, Device: en0)\n"
		taken   = "(2) Wi-Fi\n(Hardware Port: USB LAN, Device: en7)\n"
		second  = "(3) Work\n(Hardware Port: Wi-Fi, Device: en0)\n"
		off     = "(*) Old\n(Hardware Port: Wi-Fi, Device: en0)\n"
	)
	for name, c := range map[string]struct {
		order string
		ok    bool
	}{
		"renamed":                               {renamed + off, true},
		"another adapter has the old name":      {taken + renamed, true},
		"two services could be it":              {renamed + second, false},
		"only the other adapter's service left": {taken, false},
	} {
		// The fake refuses any command about a service but "Home".
		f := fakeMac{order: c.order, name: "Home", dns: tunnelDNS + "\n", ipv6: []string{"IPv6: Off"}}
		err := (&macGuard{run: f.run}).Restore(st)
		if c.ok && (err != nil || f.dns != "" || f.ipv6[0] != "IPv6: Automatic") {
			t.Errorf("%s: err = %v, settings = %+v", name, err, f)
		}
		if !c.ok && (err == nil || strings.Contains(err.Error(), "wrong service") || f.dns != tunnelDNS+"\n") {
			t.Errorf("%s: err = %v, settings = %+v", name, err, f)
		}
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

// ---- Windows: real PowerShell, with stand-ins for the networking cmdlets

type fakeAdapter struct {
	Name, GUID, DNS string
	Index           int
	IPv6            bool
}

type fakeWindows struct {
	t     *testing.T
	shell string
	file  string // the adapters, as JSON
	stuck bool   // the cmdlets report success and do nothing
}

func newWindows(t *testing.T, adapters []fakeAdapter) *fakeWindows {
	names := []string{"pwsh"}
	if runtime.GOOS == "windows" {
		names = []string{"powershell.exe", "pwsh"}
	}
	for _, name := range names {
		if shell, err := exec.LookPath(name); err == nil {
			f := &fakeWindows{t: t, shell: shell, file: filepath.Join(t.TempDir(), "adapters.json")}
			f.set(adapters)
			return f
		}
	}
	t.Skip("PowerShell is not installed")
	return nil
}

func (f *fakeWindows) set(adapters []fakeAdapter) {
	b, err := json.Marshal(adapters)
	if err == nil {
		err = os.WriteFile(f.file, b, 0o644)
	}
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fakeWindows) get() []fakeAdapter {
	b, err := os.ReadFile(f.file)
	var adapters []fakeAdapter
	if err == nil {
		err = json.Unmarshal(bytes.TrimPrefix(b, []byte("\ufeff")), &adapters)
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return adapters
}

// run is the guard's Runner. It loads the stand-ins and then runs the very
// script that would run on Windows.
func (f *fakeWindows) run(name string, args ...string) (string, error) {
	last := len(args) - 1
	if name != "powershell.exe" || args[last-1] != "-Command" {
		return "", fmt.Errorf("unexpected command %s %q", name, args)
	}
	mock, err := filepath.Abs("testdata/windows-network.ps1")
	if err != nil {
		return "", err
	}
	args = slices.Clone(args)
	// Windows PowerShell answers in the console's code page unless told otherwise.
	args[last] = "[Console]::OutputEncoding = [Text.Encoding]::GetEncoding(437); . ([scriptblock]::Create([IO.File]::ReadAllText(" + psQuote(mock) + "))); " + args[last]
	cmd := exec.Command(f.shell, args...)
	cmd.Env = append(os.Environ(), "FAKE_ADAPTERS="+f.file, "FAKE_STUCK=", "NO_COLOR=1")
	if f.stuck {
		cmd.Env = append(cmd.Env, "FAKE_STUCK=1")
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, stderr.String())
	}
	return string(out), nil
}

func TestWindowsRoundTrip(t *testing.T) {
	// Without escaping, the second name is a pattern that matches the third.
	orig := []fakeAdapter{
		{Name: "Wi-Fi", GUID: "{A}", Index: 5, IPv6: true},
		{Name: "Bob's [5G]", GUID: "{B}", Index: 9, DNS: "192.0.2.53,192.0.2.54"},
		{Name: "Bob's 5", GUID: "{C}", Index: 12, DNS: "192.0.2.99", IPv6: true},
		{Name: "以太网", GUID: "{D}", Index: 14, IPv6: true},
	}
	for _, i := range []int{0, 1, 3} {
		t.Run(orig[i].Name, func(t *testing.T) {
			t.Parallel()
			f := newWindows(t, orig)
			g := &windowsGuard{run: f.run}
			st := snapshot(t, g, orig[i].Name)
			if got := st.Links[0].Name; got != orig[i].Name {
				t.Errorf("saved under the name %q", got)
			}
			if err := g.Apply(st, tunnelDNS); err != nil {
				t.Fatal(err)
			}
			want := slices.Clone(orig)
			want[i].DNS, want[i].IPv6 = tunnelDNS, false
			if got := f.get(); !slices.Equal(got, want) {
				t.Errorf("while connected: %+v, want %+v", got, want)
			}
			// While connected the adapter gets a new name, and another one the old.
			want[i].Name, want[2].Name = "renamed", orig[i].Name
			f.set(want)
			if err := g.Restore(st); err != nil {
				t.Fatal(err)
			}
			want[i].DNS, want[i].IPv6 = orig[i].DNS, orig[i].IPv6
			if got := f.get(); !slices.Equal(got, want) {
				t.Errorf("after restore: %+v, want %+v", got, want)
			}
		})
	}
}

func TestWindowsProblems(t *testing.T) {
	t.Parallel()
	f := newWindows(t, []fakeAdapter{{Name: "Wi-Fi", GUID: "{A}", Index: 5, IPv6: true}})
	g := &windowsGuard{run: f.run}
	st := snapshot(t, g, "Wi-Fi")
	f.stuck = true
	if g.Apply(st, tunnelDNS) == nil {
		t.Error("a change that did not happen was reported as done")
	}
	f.stuck = false
	f.set([]fakeAdapter{{Name: "Wi-Fi", GUID: "{B}", Index: 5, IPv6: true}})
	if g.Restore(st) == nil {
		t.Error("restoring a missing adapter was reported as done")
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
