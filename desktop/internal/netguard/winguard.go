package netguard

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// windowsGuard uses the PowerShell networking cmdlets. These settings survive a
// restart of the computer.
type windowsGuard struct{ run Runner }

func (g *windowsGuard) ps(script string) (string, error) {
	return g.run("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"$ErrorActionPreference='Stop'; "+
			"try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false } catch { }; "+script)
}

// psRead reads the adapters in $adapters. Get-DnsClientServerAddress also lists
// servers that came from DHCP, so the servers set by hand are taken from the
// registry, where they are stored apart.
const psRead = `
$rows = foreach ($a in $adapters) {
  $g = $a.InterfaceGuid
  $k4 = Get-ItemProperty -Path "HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\$g"
  $b = Get-NetAdapterBinding -Name ([WildcardPattern]::Escape($a.Name)) -ComponentID ms_tcpip6
  [pscustomobject]@{ name = $a.Name; guid = $g; dns = [string]$k4.NameServer; ipv6 = [string][bool]$b.Enabled }
}
ConvertTo-Json -Compress -InputObject @($rows)`

func (g *windowsGuard) read(selector string) ([]Link, error) {
	out, err := g.ps("$adapters = @(Get-NetAdapter -IncludeHidden | Where-Object { " + selector + " });" + psRead)
	if err != nil {
		return nil, err
	}
	var rows []struct{ Name, GUID, DNS, IPv6 string }
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &rows); err != nil {
		return nil, fmt.Errorf("netguard: unexpected answer from PowerShell: %w", err)
	}
	var links []Link
	for _, r := range rows {
		links = append(links, Link{
			Name: r.Name, GUID: r.GUID, IPv6: strings.ToLower(r.IPv6),
			DNS: splitServers(r.DNS),
		})
	}
	return links, nil
}

func (g *windowsGuard) readGUID(guid string) (Link, error) {
	links, err := g.read("$_.InterfaceGuid -eq " + psQuote(guid))
	if err != nil {
		return Link{}, err
	}
	if len(links) != 1 {
		return Link{}, fmt.Errorf("netguard: network adapter %s is not present; plug it back in and run restore again", guid)
	}
	return links[0], nil
}

func (g *windowsGuard) Snapshot(ifaces []string) (State, error) {
	st := newState("windows")
	names := make([]string, len(ifaces))
	for i, n := range ifaces {
		names[i] = psQuote(n)
	}
	links, err := g.read("@(" + strings.Join(names, ",") + ") -contains $_.Name")
	if err != nil {
		return State{}, err
	}
	if len(links) == 0 {
		return State{}, fmt.Errorf("netguard: no network adapter named %s", strings.Join(ifaces, " or "))
	}
	st.Links = links
	return st, nil
}

func (g *windowsGuard) Apply(st State, dns string) error {
	for _, l := range st.Links {
		want := l
		want.DNS, want.IPv6 = []string{dns}, "false"
		if err := g.write(want); err != nil {
			return err
		}
	}
	return nil
}

func (g *windowsGuard) Restore(st State) error {
	var errs []error
	for _, l := range st.Links {
		errs = append(errs, g.write(l))
	}
	return errors.Join(errs...)
}

// write sets one adapter and reads it back.
func (g *windowsGuard) write(l Link) error {
	var b strings.Builder
	fmt.Fprintf(&b, "$a = Get-NetAdapter -IncludeHidden | Where-Object { $_.InterfaceGuid -eq %s }; ", psQuote(l.GUID))
	b.WriteString("if (-not $a) { throw 'network adapter not found' }; $n = [WildcardPattern]::Escape($a.Name); ")
	verb := "Disable"
	if l.IPv6 == "true" {
		verb = "Enable"
	}
	fmt.Fprintf(&b, "%s-NetAdapterBinding -Name $n -ComponentID ms_tcpip6; ", verb)
	if len(l.DNS) == 0 {
		// Set-DnsClientServerAddress -ResetServerAddresses would also drop IPv6
		// servers, which we never touched. netsh resets IPv4 alone.
		b.WriteString("netsh interface ipv4 set dnsservers name=$($a.ifIndex) source=dhcp | Out-Null; ")
		b.WriteString("if ($LASTEXITCODE -ne 0) { throw 'netsh could not reset the DNS servers' }; ")
	} else {
		q := make([]string, len(l.DNS))
		for i, s := range l.DNS {
			q[i] = psQuote(s)
		}
		fmt.Fprintf(&b, "Set-DnsClientServerAddress -InterfaceIndex $a.ifIndex -ServerAddresses @(%s); ", strings.Join(q, ","))
	}
	b.WriteString("Clear-DnsClientCache")
	if _, err := g.ps(b.String()); err != nil {
		return err
	}
	got, err := g.readGUID(l.GUID)
	if err != nil {
		return err
	}
	want := l
	want.Name = got.Name // a rename in between is not our business
	if !reflect.DeepEqual(got, want) {
		return fmt.Errorf("netguard: the settings of %q are %+v, wanted %+v", l.Name, got, want)
	}
	return nil
}

func splitServers(s string) []string {
	f := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })
	if len(f) == 0 {
		return nil
	}
	return f
}

// psQuote makes a single-quoted PowerShell string. PowerShell also accepts
// typographic quotes as string delimiters, so those are doubled too.
func psQuote(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		if strings.ContainsRune("'\u2018\u2019\u201a\u201b", r) {
			b.WriteRune(r)
		}
		b.WriteRune(r)
	}
	b.WriteByte('\'')
	return b.String()
}
