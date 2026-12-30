//go:build linux

package netguard

// Linux command builders. They return argv slices so the helper can run them
// through one Runner (and tests can assert them without root).
//
// TODO(agent):
//   - exec these as root (helper) and parse/verify the result;
//   - for DNSMode "resolvconf": write /etc/resolv.conf atomically, keep a copy
//     of the original contents in the state (add a field), and re-write it
//     from a watchdog when a network manager overwrites it;
//   - detect systemd-resolved with `resolvectl status` and set DNSMode;
//   - read /proc/sys/net/ipv6/conf/<iface>/disable_ipv6 to fill IPv6Enabled.

// ApplyCommands returns the commands that point DNS at tunDNS (inside the
// tunnel) and disable IPv6 on the uplink interface.
func ApplyCommands(st State, tunDNS string) [][]string {
	var cmds [][]string
	switch st.DNSMode {
	case "resolved":
		// systemd-resolved: give the tun its own resolver + "route all domains".
		cmds = append(cmds,
			[]string{"resolvectl", "dns", st.TUNName, tunDNS},
			[]string{"resolvectl", "domain", st.TUNName, "~."},
			[]string{"resolvectl", "default-route", st.TUNName, "true"},
		)
	default: // "resolvconf"
		// Replace the nameserver line. (Template only — the real implementation
		// must back up the file's bytes inside State and write atomically.)
		cmds = append(cmds, []string{"sh", "-c", "printf 'nameserver " + tunDNS + "\\n' > /etc/resolv.conf"})
	}
	// IPv6 off on the uplink so nothing escapes the tunnel.
	cmds = append(cmds, []string{"sysctl", "-w", "net.ipv6.conf." + st.Interface + ".disable_ipv6=1"})
	return cmds
}

// RestoreCommands returns the commands that put DNS and IPv6 back.
func RestoreCommands(st State) [][]string {
	var cmds [][]string
	switch st.DNSMode {
	case "resolved":
		cmds = append(cmds, []string{"resolvectl", "revert", st.TUNName})
		// resolvectl revert resets the per-link DNS; flushing the cache helps.
		cmds = append(cmds, []string{"resolvectl", "flush-caches"})
	default:
		// Must restore the ORIGINAL resolv.conf bytes saved in State (TODO).
		cmds = append(cmds, []string{"sh", "-c", "echo 'TODO: restore /etc/resolv.conf from saved copy' >&2; exit 1"})
	}
	if st.IPv6Enabled {
		cmds = append(cmds, []string{"sysctl", "-w", "net.ipv6.conf." + st.Interface + ".disable_ipv6=0"})
	}
	return cmds
}
