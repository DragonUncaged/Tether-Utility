//go:build darwin

package netguard

// macOS command builders (mirrors the vendor's public tlu-mac-tunnel.sh).
//
// TODO(agent):
//   - Interface is the *network service name* (e.g. "Wi-Fi"), found with:
//     `route -n get default` -> interface: en0, then
//     `networksetup -listnetworkserviceorder` -> service name;
//   - DNS proof: `networksetup -getdnsservers "<service>"` (prints "There aren't
//     any DNS Servers set..." for DHCP);
//   - flush: `killall -HUP mDNSResponder`.

// ApplyCommands points the service's DNS inside the tunnel and turns IPv6 off.
func ApplyCommands(st State, tunDNS string) [][]string {
	return [][]string{
		{"networksetup", "-setdnsservers", st.Interface, tunDNS},
		{"networksetup", "-setv6off", st.Interface},
		{"killall", "-HUP", "mDNSResponder"},
	}
}

// RestoreCommands puts DNS + IPv6 back.
func RestoreCommands(st State) [][]string {
	var cmds [][]string
	if len(st.DNSServers) == 0 {
		cmds = append(cmds, []string{"networksetup", "-setdnsservers", st.Interface, "Empty"})
	} else {
		args := append([]string{"-setdnsservers", st.Interface}, st.DNSServers...)
		cmds = append(cmds, append([]string{"networksetup"}, args...))
	}
	if st.IPv6Enabled {
		cmds = append(cmds, []string{"networksetup", "-setv6automatic", st.Interface})
	}
	cmds = append(cmds, []string{"killall", "-HUP", "mDNSResponder"})
	return cmds
}
