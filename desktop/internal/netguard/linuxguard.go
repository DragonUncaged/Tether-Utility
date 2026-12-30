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

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/brand"
)

// linuxGuard edits /etc/resolv.conf and the per-interface disable_ipv6 switch.
//
// With systemd-resolved, resolv.conf is left alone: the engine registers its own
// DNS server on the tunnel interface, and that registration goes away together
// with the interface.
//
// The routing rules are the engine's and it removes them itself, unless it is
// killed. Restore deletes what is left of them.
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
	st.BootID = g.bootID()
	for _, name := range ifaces {
		if name != filepath.Base(name) || name == "." || name == ".." {
			return State{}, fmt.Errorf("netguard: odd interface name %q", name)
		}
		l := Link{Name: name}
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
			if out, err = g.run("ip", "-6", "route", "show", "dev", name); err != nil {
				return State{}, err
			}
			l.Routes6 = staticRoutes(out)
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
	errs := []error{g.removeRules("-4"), g.removeRules("-6")}
	for _, l := range st.Links {
		errs = append(errs, g.restoreIPv6(l, st.BootID != "" && st.BootID == g.bootID()))
	}
	errs = append(errs, g.restoreResolv(st.ResolvConf))
	return errors.Join(errs...)
}

// removeRules deletes the policy routing rules in the engine's number range.
func (g *linuxGuard) removeRules(family string) error {
	for range 100 {
		out, err := g.run("ip", family, "rule", "show")
		if err != nil {
			if family == "-6" {
				return nil // a kernel without IPv6
			}
			return err
		}
		ours := ""
		for _, line := range strings.Split(out, "\n") {
			number, _, _ := strings.Cut(line, ":")
			n, err := strconv.Atoi(strings.TrimSpace(number))
			if err == nil && n >= brand.LinuxRules && n < brand.LinuxRules+brand.LinuxRuleCount {
				ours = strconv.Itoa(n)
				break
			}
		}
		if ours == "" {
			return nil
		}
		if _, err := g.run("ip", family, "rule", "del", "pref", ours); err != nil {
			return err
		}
	}
	return errors.New("netguard: the engine's routing rules do not go away")
}

func (g *linuxGuard) restoreIPv6(l Link, sameBoot bool) error {
	if l.IPv6 == "" {
		return nil
	}
	if _, err := os.Stat(g.ipv6Path(l.Name)); errors.Is(err, os.ErrNotExist) {
		return nil // the interface is gone, and its setting with it
	}
	if err := g.setIPv6(l.Name, l.IPv6); err != nil {
		return err
	}
	// After a restart the system's own configuration has already set these up.
	if l.IPv6 != "0" || !sameBoot {
		return nil
	}
	for _, a := range l.Addrs6 {
		if _, err := g.run("ip", "-6", "addr", "replace", a, "dev", l.Name); err != nil {
			return err
		}
	}
	for _, r := range l.Routes6 {
		args := append([]string{"-6", "route", "replace"}, strings.Fields(r)...)
		if _, err := g.run("ip", append(args, "dev", l.Name)...); err != nil {
			return err
		}
	}
	// NetworkManager keeps IPv6 addresses itself and does not notice that the
	// kernel dropped them. Where it is not in charge this fails harmlessly.
	_, _ = g.run("nmcli", "device", "reapply", l.Name)

	out, err := g.run("ip", "-6", "-o", "addr", "show", "dev", l.Name, "scope", "global")
	if err != nil {
		return err
	}
	have := staticAddrs(out)
	for _, a := range l.Addrs6 {
		if !slices.Contains(have, a) {
			return fmt.Errorf("netguard: IPv6 address %s did not come back on %s", a, l.Name)
		}
	}
	return nil
}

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

// staticRoutes picks the routes somebody configured out of `ip -6 route show`.
func staticRoutes(out string) []string {
	var routes []string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] == "nexthop" || f[0] == "multicast" || f[0] == "fe80::/64" || slices.Contains(f, "expires") {
			continue
		}
		if i := slices.Index(f, "proto"); i >= 0 && i+1 < len(f) && (f[i+1] == "kernel" || f[i+1] == "ra") {
			continue
		}
		f = slices.DeleteFunc(f, func(s string) bool { return s == "linkdown" || s == "dead" })
		routes = append(routes, strings.Join(f, " "))
	}
	return routes
}
