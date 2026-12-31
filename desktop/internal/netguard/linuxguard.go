package netguard

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/brand"
)

// linuxGuard edits /etc/resolv.conf and the per-interface disable_ipv6 switch.
//
// With systemd-resolved, resolv.conf is left alone: the engine registers its own
// DNS server on the tunnel interface, and that registration goes away together
// with the interface.
//
// The routing rules are the engine's and it removes them itself, unless it is
// killed. Restore deletes what is left of them, and nothing else: Snapshot made
// sure that their numbers were free.
type linuxGuard struct {
	root string // "/" except in tests
	run  Runner
}

const resolvMarker = "# Written by " + brand.Name + " while it is connected. The original is put back afterwards.\n"

func (g *linuxGuard) resolvPath() string { return filepath.Join(g.root, "etc/resolv.conf") }

func (g *linuxGuard) ipv6Path(iface string) string {
	return filepath.Join(g.root, "proc/sys/net/ipv6/conf", iface, "disable_ipv6")
}

func (g *linuxGuard) bootID() string {
	b, _ := os.ReadFile(filepath.Join(g.root, "proc/sys/kernel/random/boot_id"))
	return strings.TrimSpace(string(b))
}

func (g *linuxGuard) Snapshot(ifaces []string) (State, error) {
	st := newState("linux")
	if st.BootID = g.bootID(); st.BootID == "" {
		return State{}, errors.New("netguard: this system does not tell its boot ID, so the settings could not be restored safely")
	}
	for _, family := range []string{"-4", "-6"} {
		rules, err := g.rulesInRange(family)
		if err != nil {
			return State{}, err
		}
		if len(rules) > 0 {
			return State{}, fmt.Errorf("netguard: another program uses the routing rule numbers %d to %d (%q). Stop it, or use --mode local",
				brand.LinuxRules, brand.LinuxRules+brand.LinuxRuleCount-1, strings.Join(rules[0], " "))
		}
	}
	for _, name := range ifaces {
		if name != filepath.Base(name) || name == "." || name == ".." {
			return State{}, fmt.Errorf("netguard: odd interface name %q", name)
		}
		l := Link{Name: name}
		var err error
		if l.Index, err = g.index(name); err != nil {
			return State{}, err
		}
		v, err := readTrim(g.ipv6Path(name))
		switch {
		case errors.Is(err, os.ErrNotExist): // a kernel without IPv6
		case err != nil:
			return State{}, err
		case v != "0" && v != "1":
			return State{}, fmt.Errorf("netguard: unexpected disable_ipv6 value %q on %s", v, name)
		default:
			l.IPv6 = v
		}
		if l.IPv6 == "0" {
			out, err := g.run("ip", "-6", "-o", "addr", "show", "dev", name, "scope", "global")
			if err != nil {
				return State{}, err
			}
			l.Addrs6 = staticAddrs(out)
			routes, unknown, err := g.routes6(name)
			if err != nil {
				return State{}, err
			}
			if unknown != "" {
				return State{}, fmt.Errorf("netguard: the IPv6 route %q on %s could not be restored afterwards. Remove it, or use --mode local", unknown, name)
			}
			l.Routes6 = routes
		}
		st.Links = append(st.Links, l)
	}
	rc, err := g.snapshotResolv()
	if err != nil {
		return State{}, err
	}
	st.ResolvConf = rc
	return st, nil
}

func (g *linuxGuard) snapshotResolv() (*ResolvConf, error) {
	fi, err := os.Lstat(g.resolvPath())
	if errors.Is(err, os.ErrNotExist) {
		return &ResolvConf{Missing: true}, nil
	}
	if err != nil {
		return nil, err
	}
	rc := &ResolvConf{Mode: uint32(fi.Mode().Perm())}
	if fi.Mode()&os.ModeSymlink != 0 {
		if rc.Symlink, err = os.Readlink(g.resolvPath()); err != nil {
			return nil, err
		}
	}
	if strings.Contains(rc.Symlink, "systemd/resolve") {
		return nil, nil
	}
	content, err := os.ReadFile(g.resolvPath())
	if err != nil && !(rc.Symlink != "" && errors.Is(err, os.ErrNotExist)) {
		return nil, err
	}
	if bytes.Contains(content, []byte("127.0.0.53")) {
		return nil, nil
	}
	if bytes.HasPrefix(content, []byte(resolvMarker)) {
		return nil, errors.New("netguard: /etc/resolv.conf still points into the tunnel, but the saved original is gone; fix that file by hand first")
	}
	if rc.Symlink == "" {
		rc.Content = content
	}
	return rc, nil
}

func (g *linuxGuard) Apply(st State, dns string) error {
	for _, l := range st.Links {
		if l.IPv6 != "" {
			if err := g.setIPv6(l.Name, "1"); err != nil {
				return err
			}
		}
	}
	if st.ResolvConf == nil {
		return nil
	}
	if st.ResolvConf.Symlink != "" {
		// Writing through the link would change a file another program owns.
		if err := os.Remove(g.resolvPath()); err != nil {
			return err
		}
	}
	want := []byte(resolvMarker + "nameserver " + dns + "\n")
	return g.writeResolv(want, 0o644)
}

func (g *linuxGuard) Restore(st State) error {
	switch now := g.bootID(); {
	case st.BootID == "" || now == "":
		return errors.New("netguard: cannot tell whether the computer restarted since the settings were saved, so nothing was changed. Restore them by hand, as docs/troubleshooting.md describes")
	case st.BootID != now:
		// The restart undid the rules and the IPv6 switches. What is there now
		// belongs to the new start, even under the same names.
		return g.restoreResolv(st.ResolvConf)
	}
	errs := []error{g.removeRules("-4"), g.removeRules("-6")}
	for _, l := range st.Links {
		errs = append(errs, g.restoreIPv6(l))
	}
	errs = append(errs, g.restoreResolv(st.ResolvConf))
	return errors.Join(errs...)
}

// rulesInRange lists the policy routing rules with the engine's numbers. The
// first word of each is the number, the rest is what "ip rule del" takes.
func (g *linuxGuard) rulesInRange(family string) ([][]string, error) {
	out, err := g.run("ip", family, "rule", "show")
	if err != nil {
		if family == "-6" {
			return nil, nil // a kernel without IPv6
		}
		return nil, err
	}
	var rules [][]string
	for _, line := range strings.Split(out, "\n") {
		number, rule, _ := strings.Cut(line, ":")
		n, err := strconv.Atoi(strings.TrimSpace(number))
		if err != nil || n < brand.LinuxRules || n >= brand.LinuxRules+brand.LinuxRuleCount {
			continue
		}
		// "[detached]" says that the tunnel interface is gone.
		words := slices.DeleteFunc(strings.Fields(rule), func(w string) bool { return strings.HasPrefix(w, "[") })
		rules = append(rules, append([]string{strconv.Itoa(n)}, words...))
	}
	return rules, nil
}

// engineRule recognises the rules sing-box makes: they lead into its table, or
// to the empty rule at the end of its list, or keep local networks reachable.
func engineRule(rule []string) bool {
	end := strconv.Itoa(brand.LinuxRules + 10)
	what := strings.Join(rule[1:], " ")
	for i, w := range rule[:len(rule)-1] {
		if w == "lookup" && rule[i+1] == strconv.Itoa(brand.LinuxTable) || w == "goto" && rule[i+1] == end {
			return true
		}
	}
	return rule[0] == end && what == "from all nop" ||
		what == "not from all dport 53 lookup main suppress_prefixlength 0"
}

// removeRules deletes the engine's routing rules. Each is named in full, because
// a number alone may also match a rule somebody else has added since.
func (g *linuxGuard) removeRules(family string) error {
	rules, err := g.rulesInRange(family)
	if err != nil {
		return err
	}
	for _, r := range slices.DeleteFunc(rules, func(r []string) bool { return !engineRule(r) }) {
		if _, err := g.run("ip", append([]string{family, "rule", "del", "pref"}, r...)...); err != nil {
			return err
		}
	}
	if rules, err = g.rulesInRange(family); err != nil {
		return err
	}
	if slices.ContainsFunc(rules, engineRule) {
		return errors.New("netguard: the engine's routing rules do not go away")
	}
	return nil
}

func (g *linuxGuard) index(iface string) (int, error) {
	s, err := readTrim(filepath.Join(g.root, "sys/class/net", iface, "ifindex"))
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(s)
}

// nameOf finds an interface by number, or returns "" when it is gone.
func (g *linuxGuard) nameOf(index int) (string, error) {
	entries, err := os.ReadDir(filepath.Join(g.root, "sys/class/net"))
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if n, err := g.index(e.Name()); err == nil && n == index {
			return e.Name(), nil
		}
	}
	return "", nil
}

func (g *linuxGuard) restoreIPv6(l Link) error {
	if l.IPv6 == "" {
		return nil
	}
	if l.Index == 0 {
		return fmt.Errorf("netguard: cannot tell whether %s is still the same adapter, so it was left alone. Restart the computer and run restore again", l.Name)
	}
	name, err := g.nameOf(l.Index)
	if err != nil {
		return err
	}
	if name == "" {
		return nil // the interface is gone, and its setting with it
	}
	if err := g.setIPv6(name, l.IPv6); err != nil {
		return err
	}
	if l.IPv6 != "0" {
		return nil
	}
	// NetworkManager keeps IPv6 settings itself and does not notice that the
	// kernel dropped them. Where it is not in charge this fails harmlessly.
	_, _ = g.run("nmcli", "device", "reapply", name)
	for _, a := range l.Addrs6 {
		if _, err := g.run("ip", "-6", "addr", "replace", a, "dev", name); err != nil {
			return err
		}
	}
	for _, r := range l.Routes6 {
		args := append(append([]string{"-6", "route", "replace"}, strings.Fields(r)...), "dev", name)
		_, err := g.run("ip", args...)
		// A route with a source address has to wait until the kernel has checked
		// that nobody else uses that address.
		for try := 0; err != nil && strings.Contains(r, " src ") && try < 20; try++ {
			time.Sleep(addressCheck)
			_, err = g.run("ip", args...)
		}
		if err != nil {
			return err
		}
	}

	out, err := g.run("ip", "-6", "-o", "addr", "show", "dev", name, "scope", "global")
	if err != nil {
		return err
	}
	routes, _, err := g.routes6(name)
	if err != nil {
		return err
	}
	have := append(staticAddrs(out), routes...)
	for _, want := range slices.Concat(l.Addrs6, l.Routes6) {
		if !slices.Contains(have, want) {
			return fmt.Errorf("netguard: the IPv6 setting %q did not come back on %s", want, name)
		}
	}
	return nil
}

// addressCheck is the pause between two tries. Tests shorten it.
var addressCheck = 250 * time.Millisecond

func (g *linuxGuard) restoreResolv(rc *ResolvConf) error {
	if rc == nil {
		return nil
	}
	cur, err := os.ReadFile(g.resolvPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// A file without our marker was written by someone else since, for example by
	// a network manager after a restart. It is newer than our copy, so keep it.
	if len(bytes.TrimSpace(cur)) > 0 && !bytes.HasPrefix(cur, []byte(resolvMarker)) {
		return nil
	}
	if rc.Missing || rc.Symlink != "" {
		if err := os.Remove(g.resolvPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	switch {
	case rc.Missing:
		return nil
	case rc.Symlink != "":
		if err := os.Symlink(rc.Symlink, g.resolvPath()); err != nil {
			return err
		}
		if got, err := os.Readlink(g.resolvPath()); err != nil || got != rc.Symlink {
			return fmt.Errorf("netguard: /etc/resolv.conf was not restored (link %q, %v)", got, err)
		}
		return nil
	}
	return g.writeResolv(rc.Content, os.FileMode(rc.Mode))
}

// writeResolv writes in place, because in containers resolv.conf is often a
// mount that cannot be replaced, and reads the result back.
func (g *linuxGuard) writeResolv(content []byte, mode os.FileMode) error {
	if err := os.WriteFile(g.resolvPath(), content, mode); err != nil {
		return err
	}
	got, err := os.ReadFile(g.resolvPath())
	if err != nil {
		return err
	}
	if !bytes.Equal(got, content) {
		return errors.New("netguard: /etc/resolv.conf does not hold what was written to it")
	}
	return nil
}

func (g *linuxGuard) setIPv6(iface, value string) error {
	if err := os.WriteFile(g.ipv6Path(iface), []byte(value), 0o644); err != nil {
		return err
	}
	got, err := readTrim(g.ipv6Path(iface))
	if err != nil {
		return err
	}
	if got != value {
		return fmt.Errorf("netguard: disable_ipv6 on %s is %q, wanted %q", iface, got, value)
	}
	return nil
}

func readTrim(path string) (string, error) {
	b, err := os.ReadFile(path)
	return strings.TrimSpace(string(b)), err
}

// staticAddrs picks the addresses somebody configured out of
// `ip -6 -o addr show`. Automatic ones come back by themselves.
func staticAddrs(out string) []string {
	var addrs []string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		i := slices.Index(f, "inet6")
		if i < 0 || i+1 >= len(f) || slices.Contains(f, "dynamic") || slices.Contains(f, "temporary") {
			continue
		}
		addrs = append(addrs, f[i+1])
	}
	return addrs
}

// routes6 returns the IPv6 routes somebody configured on iface, in all tables:
// turning IPv6 off drops them from every one. unknown is the first route this
// program would not know how to put back.
func (g *linuxGuard) routes6(iface string) (routes []string, unknown string, err error) {
	out, err := g.run("ip", "-6", "route", "show", "table", "all", "dev", iface)
	if err != nil {
		return nil, "", err
	}
	routes, unknown = staticRoutes(out)
	return routes, unknown, nil
}

// staticRoutes picks the routes somebody configured out of `ip -6 route show`.
// The others come back by themselves.
func staticRoutes(out string) (routes []string, unknown string) {
	refuse := func(route string) {
		if unknown == "" {
			unknown = route
		}
	}
	head := "" // the last route that was not automatic
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if f[0] == "nexthop" { // one more path of the route above
			if head != "" {
				refuse(head)
			}
			continue
		}
		head = ""
		if f[0] == "multicast" || f[0] == "fe80::/64" || slices.Contains(f, "expires") {
			continue
		}
		if i := slices.Index(f, "proto"); i >= 0 && i+1 < len(f) && (f[i+1] == "kernel" || f[i+1] == "ra") {
			continue
		}
		f = slices.DeleteFunc(f, func(s string) bool { return slices.Contains(routeState, s) })
		head = strings.Join(f, " ")
		if !replayable(f) {
			refuse(head)
			continue
		}
		routes = append(routes, head)
	}
	return routes, unknown
}

var (
	// routeState is what "ip route show" adds about the moment.
	routeState = []string{"linkdown", "dead", "offload", "trap", "rt_offload", "rt_trap"}
	// routeOptions are followed by one value, and "ip route replace" takes both
	// just as they are shown.
	routeOptions = []string{"via", "from", "src", "table", "proto", "metric", "pref", "mtu", "advmss", "hoplimit", "initcwnd", "initrwnd"}
)

// replayable reports whether "ip route replace" takes a route as it is shown.
func replayable(f []string) bool {
	if f[0] == "local" || f[0] == "anycast" {
		f = f[1:]
	}
	for i := 1; i < len(f); i++ {
		switch {
		case f[i] == "onlink":
		case slices.Contains(routeOptions, f[i]) && i+1 < len(f):
			i++
		default:
			return false
		}
	}
	return len(f) > 0
}
