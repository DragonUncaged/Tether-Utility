//go:build windows

package netguard

// Windows command builders (mirrors the vendor's public TLU-Windows-Setup.cmd).
//
// The vendor's script shows the exact calls; this template lists them as argv
// slices so the helper can run them. NOTE: the "set-dns" step needs the
// *uplink* InterfaceIndex (find it with Find-NetRoute -RemoteIPAddress <phone>),
// and the state stores the adapter GUID (survives index changes).
//
// TODO(agent):
//   - implement Runner for PowerShell/PowerShell.exe with -NoProfile
//     -ExecutionPolicy Bypass -Command <one-liner>;
//   - register the crash-recovery scheduled task "TLU network restore"
//     (AtStartup + AtLogOn, SYSTEM, 20s delay) when applying, and unregister it
//     in Clear();
//   - verify with Get-DnsClientServerAddress + Find-NetRoute (see script).

// ApplyCommands: DNS -> tun, IPv6 binding off on the uplink, flush cache.
func ApplyCommands(st State, tunDNS string) [][]string {
	return [][]string{
		{"powershell", "-NoProfile", "-Command",
			"Set-DnsClientServerAddress -InterfaceIndex " + st.Interface + " -ServerAddresses " + tunDNS},
		{"powershell", "-NoProfile", "-Command",
			"Disable-NetAdapterBinding -Name '" + st.Interface + "' -ComponentID ms_tcpip6"},
		{"powershell", "-NoProfile", "-Command", "Clear-DnsClientCache"},
	}
}

// RestoreCommands: DNS back to DHCP (or the saved list), IPv6 binding back on.
func RestoreCommands(st State) [][]string {
	dnsCmd := "Set-DnsClientServerAddress -InterfaceIndex " + st.Interface + " -ResetServerAddresses"
	if len(st.DNSServers) > 0 {
		dnsCmd = "Set-DnsClientServerAddress -InterfaceIndex " + st.Interface + " -ServerAddresses " + joinComma(st.DNSServers)
	}
	var cmds [][]string
	cmds = append(cmds, []string{"powershell", "-NoProfile", "-Command", dnsCmd})
	if st.IPv6Enabled {
		cmds = append(cmds, []string{"powershell", "-NoProfile", "-Command",
			"Enable-NetAdapterBinding -Name '" + st.Interface + "' -ComponentID ms_tcpip6"})
	}
	cmds = append(cmds, []string{"powershell", "-NoProfile", "-Command", "Clear-DnsClientCache"})
	return cmds
}

func joinComma(v []string) string {
	out := ""
	for i, s := range v {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out
}
