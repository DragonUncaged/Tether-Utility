// Package engine finds, verifies, configures and runs sing-box, the separate
// program that carries the traffic.
package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/brand"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"
)

// Mode is how the computer uses the phone.
type Mode string

const (
	ModeTunnel Mode = "tunnel" // the whole computer, through a TUN interface
	ModeLocal  Mode = "local"  // one proxy port on 127.0.0.1, nothing else changes
)

const (
	tunAddr4 = "172.19.0.1/30"
	tunAddr6 = "fdfe:dcba:9876::1/126"
	// TunnelAddr is this computer's address inside the tunnel.
	TunnelAddr = "172.19.0.1"
	// TunnelDNS is the resolver address the engine answers on inside the tunnel.
	TunnelDNS = "172.19.0.2"
	// remoteDNS is asked over TCP through the phone, never directly.
	remoteDNS = "8.8.8.8"
)

// Options are the inputs needed to render a config.
type Options struct {
	Host      string      // the phone's address, an IP literal
	Port      int         // the phone's SOCKS5 port
	Auth      socks5.Auth // empty when the phone wants no login
	Mode      Mode
	Platform  string // GOOS value; only "windows" and "darwin" differ from the default
	LocalPort int    // listening port, required for ModeLocal
	// Uplink is the interface the phone is reached through. When set, the
	// engine's own connection to the phone is pinned to it, so it cannot move to
	// another network. Tunnel mode only.
	Uplink string
}

type object = map[string]any

// Build renders the sing-box config. The result may contain the proxy password:
// pass it to the engine on stdin and do not write it to disk or to a log.
func Build(o Options) ([]byte, error) {
	host, err := netip.ParseAddr(o.Host)
	if err != nil || host.Zone() != "" {
		return nil, fmt.Errorf("engine: %q is not an IP address", o.Host)
	}
	host = host.Unmap()
	if o.Port < 1 || o.Port > 65535 {
		return nil, fmt.Errorf("engine: port %d is out of range", o.Port)
	}
	if err := o.Auth.Validate(); err != nil {
		return nil, err
	}

	phone := object{
		"type": "socks", "tag": "phone", "version": "5",
		"server": host.String(), "server_port": o.Port,
	}
	if o.Auth != (socks5.Auth{}) {
		phone["username"], phone["password"] = o.Auth.User, o.Auth.Pass
	}
	cfg := object{"log": object{"level": "info", "timestamp": false}}

	switch o.Mode {
	case ModeLocal:
		if o.LocalPort < 1 || o.LocalPort > 65535 {
			return nil, fmt.Errorf("engine: local port %d is out of range", o.LocalPort)
		}
		// No DNS block: names go to the phone unresolved.
		cfg["inbounds"] = []object{{
			"type": "mixed", "tag": "local", "listen": "127.0.0.1", "listen_port": o.LocalPort,
		}}
		cfg["outbounds"] = []object{phone}
		cfg["route"] = object{"final": "phone"}

	case ModeTunnel:
		if !host.Is4() {
			return nil, errors.New("engine: whole-computer mode needs the phone's IPv4 address")
		}
		direct := object{"type": "direct", "tag": "direct"}
		if o.Uplink != "" {
			phone["bind_interface"] = o.Uplink
			direct["bind_interface"] = o.Uplink
		}
		tun := object{
			"type": "tun", "tag": "tun", "address": []string{tunAddr4, tunAddr6}, "mtu": 1500,
			"auto_route": true, "strict_route": true, "stack": "gvisor",
		}
		if !strings.EqualFold(o.Platform, "darwin") {
			tun["interface_name"] = brand.TUNName
		}
		if strings.EqualFold(o.Platform, "linux") {
			tun["iproute2_table_index"] = brand.LinuxTable
			tun["iproute2_rule_index"] = brand.LinuxRules
		}
		if strings.EqualFold(o.Platform, "windows") {
			// Two half routes always beat a default route. Windows can move its
			// default route back to Wi-Fi while the phone is silent.
			tun["route_address"] = []string{"0.0.0.0/1", "128.0.0.0/1", "::/1", "8000::/1"}
		}
		cfg["dns"] = object{
			"servers": []object{{"type": "tcp", "tag": "remote", "server": remoteDNS, "detour": "phone"}},
			// The tunnel carries IPv4 only, so IPv6 and HTTPS/SVCB lookups get an
			// empty answer and applications go straight to IPv4.
			"rules":    []object{{"query_type": []string{"AAAA", "HTTPS"}, "action": "predefined"}},
			"final":    "remote",
			"strategy": "ipv4_only",
		}
		cfg["inbounds"] = []object{tun}
		cfg["outbounds"] = []object{phone, direct}
		cfg["route"] = object{
			"rules": []object{
				{"port": 53, "action": "hijack-dns"},
				{"ip_cidr": []string{host.String() + "/32"}, "action": "route", "outbound": "direct"},
				{"ip_version": 6, "action": "reject", "no_drop": true},
			},
			"final":                   "phone",
			"auto_detect_interface":   true,
			"default_domain_resolver": "remote",
		}

	default:
		return nil, fmt.Errorf("engine: unknown mode %q", o.Mode)
	}
	return json.MarshalIndent(cfg, "", "  ")
}
