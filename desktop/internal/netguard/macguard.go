package netguard

import (
	"errors"
	"fmt"
	"net/netip"
	"reflect"
	"strings"
)

// macGuard uses networksetup, which works on network services ("Wi-Fi") and not
// on devices ("en0"). These settings survive a restart of the computer.
type macGuard struct{ run Runner }

const networksetup = "/usr/sbin/networksetup"

func (g *macGuard) Snapshot(ifaces []string) (State, error) {
	st := newState("darwin")
	out, err := g.run(networksetup, "-listnetworkserviceorder")
	if err != nil {
		return State{}, err
	}
	services := parseServiceOrder(out)
	for _, dev := range ifaces {
		svc, ok := services[dev]
		if !ok {
			continue // loopback or another tunnel: no settings of its own
		}
		l, err := g.read(dev, svc)
		if err != nil {
			return State{}, err
		}
		st.Links = append(st.Links, l)
	}
	if len(st.Links) == 0 {
		return State{}, fmt.Errorf("netguard: no macOS network service uses %s", strings.Join(ifaces, " or "))
	}
	return st, nil
}

func (g *macGuard) read(dev, svc string) (Link, error) {
	l := Link{Name: dev, Service: svc}
	out, err := g.run(networksetup, "-getdnsservers", svc)
	if err != nil {
		return Link{}, err
	}
	// With automatic DNS the answer is a sentence, not a list.
	for _, f := range strings.Fields(out) {
		if a, err := netip.ParseAddr(f); err == nil {
			l.DNS = append(l.DNS, a.String())
		}
	}
	if out, err = g.run(networksetup, "-getinfo", svc); err != nil {
		return Link{}, err
	}
	info := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(line, ": "); ok {
			info[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	_, linkLocal := info["ipv6 link local address"]
	switch v := strings.ToLower(info["ipv6"]); {
	case v == "automatic", v == "off", v == "manual":
		l.IPv6 = v
	case v == "" && linkLocal: // this mode has a line of its own instead of "IPv6: ..."
		l.IPv6 = "linklocal"
	default:
		return Link{}, fmt.Errorf("netguard: unknown IPv6 setting %q on %q", info["ipv6"], svc)
	}
	if l.IPv6 == "manual" {
		l.Manual6 = []string{info["ipv6 ip address"], info["ipv6 prefix length"], info["ipv6 router"]}
		for _, v := range l.Manual6 {
			if v == "" || v == "none" {
				return Link{}, fmt.Errorf("netguard: cannot read the manual IPv6 settings of %q", svc)
			}
		}
	}
	return l, nil
}

func (g *macGuard) Apply(st State, dns string) error {
	for _, l := range st.Links {
		want := Link{Name: l.Name, Service: l.Service, DNS: []string{dns}, IPv6: "off"}
		if err := g.write(want); err != nil {
			return err
		}
	}
	g.flush()
	return nil
}

func (g *macGuard) Restore(st State) error {
	var errs []error
	for _, l := range st.Links {
		err := g.write(l)
		if err != nil {
			// The service may have a new name by now. Its device still has the old one.
			if out, lerr := g.run(networksetup, "-listnetworkserviceorder"); lerr == nil {
				if svc := parseServiceOrder(out)[l.Name]; svc != "" && svc != l.Service {
					l.Service = svc
					err = g.write(l)
				}
			}
		}
		errs = append(errs, err)
	}
	g.flush()
	return errors.Join(errs...)
}

// write sets one service and reads it back.
func (g *macGuard) write(l Link) error {
	dns := l.DNS
	if len(dns) == 0 {
		dns = []string{"Empty"}
	}
	if _, err := g.run(networksetup, append([]string{"-setdnsservers", l.Service}, dns...)...); err != nil {
		return err
	}
	var args []string
	switch l.IPv6 {
	case "automatic":
		args = []string{"-setv6automatic", l.Service}
	case "off":
		args = []string{"-setv6off", l.Service}
	case "linklocal":
		args = []string{"-setv6LinkLocal", l.Service}
	case "manual":
		args = append([]string{"-setv6manual", l.Service}, l.Manual6...)
	default:
		return fmt.Errorf("netguard: unknown IPv6 setting %q", l.IPv6)
	}
	if _, err := g.run(networksetup, args...); err != nil {
		return err
	}
	got, err := g.read(l.Name, l.Service)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(got, l) {
		return fmt.Errorf("netguard: the settings of %q are %+v, wanted %+v", l.Service, got, l)
	}
	return nil
}

// flush drops cached answers. A stale cache is a nuisance, not a failure.
func (g *macGuard) flush() {
	_, _ = g.run("/usr/bin/dscacheutil", "-flushcache")
	_, _ = g.run("/usr/bin/killall", "-HUP", "mDNSResponder")
}

// parseServiceOrder maps devices to services from
// `networksetup -listnetworkserviceorder`. The first service of a device wins.
func parseServiceOrder(out string) map[string]string {
	m := map[string]string{}
	name := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.LastIndex(line, "Device: "); strings.HasPrefix(line, "(Hardware Port:") && i >= 0 {
			dev := strings.TrimSuffix(line[i+len("Device: "):], ")")
			if _, dup := m[dev]; dev != "" && name != "" && !dup {
				m[dev] = name
			}
			name = ""
		} else if strings.HasPrefix(line, "(") {
			num, rest, ok := strings.Cut(line, ") ")
			if ok && num != "(*" { // an asterisk marks a disabled service
				name = rest
			}
		}
	}
	return m
}
