package netguard

import (
	"errors"
	"fmt"
	"net/netip"
	"reflect"
	"slices"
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
		// The first enabled service of a device is the one in use.
		i := slices.IndexFunc(services, func(s service) bool { return s.device == dev && s.enabled })
		if i < 0 {
			continue // loopback or another tunnel: no settings of its own
		}
		l, err := g.read(dev, services[i].name)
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
	out, err := g.run(networksetup, "-listnetworkserviceorder")
	if err != nil {
		return err
	}
	services := parseServiceOrder(out)
	var errs []error
	for _, l := range st.Links {
		name, err := currentService(services, l)
		if err == nil {
			l.Service = name
			err = g.write(l)
		}
		errs = append(errs, err)
	}
	g.flush()
	return errors.Join(errs...)
}

// currentService finds what the saved service is called now. The device tells
// which adapter it is: after a rename another one may have the saved name.
func currentService(services []service, l Link) (string, error) {
	var enabled []string
	for _, s := range services {
		if s.device != l.Name {
			continue
		}
		if s.name == l.Service {
			return s.name, nil
		}
		if s.enabled {
			enabled = append(enabled, s.name)
		}
	}
	if len(enabled) != 1 {
		return "", fmt.Errorf("netguard: cannot tell which network service of %s was %q, so nothing was changed there. Give it that name again in System Settings and run restore again", l.Name, l.Service)
	}
	return enabled[0], nil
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

type service struct {
	name, device string
	enabled      bool
}

// parseServiceOrder reads `networksetup -listnetworkserviceorder`.
func parseServiceOrder(out string) []service {
	var all []service
	var s service
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.LastIndex(line, "Device: "); strings.HasPrefix(line, "(Hardware Port:") && i >= 0 {
			s.device = strings.TrimSuffix(line[i+len("Device: "):], ")")
			if s.device != "" && s.name != "" {
				all = append(all, s)
			}
			s = service{}
		} else if strings.HasPrefix(line, "(") {
			if num, name, ok := strings.Cut(line, ") "); ok {
				s = service{name: name, enabled: num != "(*"} // an asterisk marks a disabled one
			}
		}
	}
	return all
}
