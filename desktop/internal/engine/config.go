// Package engine owns the sing-box side of the desktop app: it renders the
// configuration for the three desktop modes and (TODO) supervises the
// sing-box process.
//
// The templates in this file are a working skeleton based on the vendor's
// public guide (see ../../../../../TetherLink_Utility_DeepDive_and_Build_Plan.md,
// Appendix C). They are JSON *data*; the TODO is process supervision, log
// tailing, traffic polling and verification.
package engine

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// Mode is one of the desktop app's three ways to use the sharing device.
type Mode string

const (
	ModeTunnel Mode = "tunnel" // "Whole computer": TUN + DNS hijack + IPv6 off
	ModeSystem Mode = "system" // OS system proxy -> local mixed inbound
	ModeLocal  Mode = "local"  // local mixed inbound only (user points an app at it)
)

// Options are the inputs needed to render a config.
type Options struct {
	Host      string // sharing device IP (validated as an IP literal)
	Port      int    // sharing device SOCKS5 port
	Mode      Mode   // tunnel | system | local
	Platform  string // "linux" | "darwin" | "windows" (empty => linux/mac template)
	LocalPort int    // local mixed-inbound port, required for system/local
	LogFile   string // optional sing-box log file path ("" => no "log" block)
}

// Build renders the sing-box config for o. It validates the inputs and returns
// a JSON document that is syntactically valid.
func Build(o Options) ([]byte, error) {
	if net.ParseIP(o.Host) == nil {
		return nil, fmt.Errorf("engine: host %q is not an IP address", o.Host)
	}
	if o.Port < 1 || o.Port > 65535 {
		return nil, fmt.Errorf("engine: port %d out of range", o.Port)
	}

	logBlock := ""
	if o.LogFile != "" {
		logBlock = fmt.Sprintf(`"log": { "level": "info", "timestamp": true, "output": %s },`, strconv.Quote(o.LogFile))
	}

	var tmpl string
	switch o.Mode {
	case ModeTunnel:
		if strings.EqualFold(o.Platform, "windows") {
			tmpl = tunnelTemplateWindows
		} else {
			tmpl = tunnelTemplate
		}
	case ModeSystem, ModeLocal:
		if o.LocalPort < 1 || o.LocalPort > 65535 {
			return nil, fmt.Errorf("engine: local port %d out of range", o.LocalPort)
		}
		tmpl = localTemplate
	default:
		return nil, fmt.Errorf("engine: unknown mode %q", o.Mode)
	}

	out := strings.NewReplacer(
		"{{LOG}}", logBlock,
		"{{HOST}}", o.Host,
		"{{PORT}}", strconv.Itoa(o.Port),
		"{{LOCAL_PORT}}", strconv.Itoa(o.LocalPort),
	).Replace(tmpl)

	// A template bug or a bad input must never produce a config sing-box
	// silently rejects; check the JSON here.
	if !json.Valid([]byte(out)) {
		return nil, fmt.Errorf("engine: rendered config is not valid JSON")
	}
	return []byte(out), nil
}

// tunnelTemplate is the "Whole computer" config used on Linux and macOS.
// Field notes:
//   - dns.remote is resolved INSIDE the tunnel (detour phone-socks5) so no
//     query leaks to the local network.
//   - AAAA/HTTPS queries get an empty predefined answer (no IPv6, no SVCB).
//   - the tun claims 0.0.0.0/0 + ::/0 via auto_route; strict_route adds fwmark
//     rules (Linux) / rejects tunnelled traffic that tries to loop (all OSes).
//   - PHONE_IP/32 -> direct keeps the tunnel's own connection out of the tun.
const tunnelTemplate = `{
  {{LOG}}
  "dns": {
    "servers": [
      { "type": "tcp", "tag": "remote", "server": "8.8.8.8", "detour": "phone-socks5" },
      { "type": "local", "tag": "local", "detour": "direct" }
    ],
    "rules": [ { "query_type": ["AAAA", "HTTPS"], "action": "predefined" } ],
    "final": "remote",
    "strategy": "ipv4_only"
  },
  "inbounds": [
    { "type": "tun", "tag": "tun-in",
      "address": ["172.19.0.1/30", "fdfe:dcba:9876::1/126"], "mtu": 1500,
      "auto_route": true, "strict_route": true, "stack": "gvisor" }
  ],
  "outbounds": [
    { "type": "socks", "tag": "phone-socks5", "server": "{{HOST}}", "server_port": {{PORT}}, "version": "5" },
    { "type": "direct", "tag": "direct" }
  ],
  "route": {
    "rules": [
      { "port": 53, "action": "hijack-dns" },
      { "ip_cidr": ["{{HOST}}/32"], "outbound": "direct" },
      { "ip_version": 6, "action": "reject", "no_drop": true }
    ],
    "final": "phone-socks5",
    "auto_detect_interface": true,
    "default_domain_resolver": "remote"
  }
}`

// tunnelTemplateWindows is the Windows variant. Two differences that matter:
//   - fakeip for A queries (avoids a DNS round-trip per connection), plus a
//     hardcoded answer for dns.msftncsi.com so the OS connectivity probe works.
//   - half routes (0.0.0.0/1 + 128.0.0.0/1) instead of a default route:
//     Windows may switch its default route back to Wi-Fi while the phone is
//     silent; half routes always win over any default route.
const tunnelTemplateWindows = `{
  {{LOG}}
  "dns": {
    "servers": [
      { "type": "tcp", "tag": "remote", "server": "dns.google", "detour": "phone-socks5" },
      { "type": "local", "tag": "local", "detour": "direct" },
      { "type": "fakeip", "tag": "fakeip", "inet4_range": "198.18.0.0/15" }
    ],
    "rules": [
      { "domain": ["dns.msftncsi.com"], "query_type": ["A"], "action": "predefined",
        "answer": ["dns.msftncsi.com. IN A 131.107.255.255"] },
      { "query_type": ["AAAA", "HTTPS"], "action": "predefined" },
      { "query_type": ["A"], "server": "fakeip" }
    ],
    "final": "remote",
    "strategy": "ipv4_only"
  },
  "inbounds": [
    { "type": "tun", "tag": "tun-in",
      "address": ["172.19.0.1/30", "fdfe:dcba:9876::1/126"], "mtu": 1500,
      "route_address": ["0.0.0.0/1", "128.0.0.0/1", "::/1", "8000::/1"],
      "auto_route": true, "strict_route": true, "stack": "gvisor" }
  ],
  "outbounds": [
    { "type": "socks", "tag": "phone-socks5", "server": "{{HOST}}", "server_port": {{PORT}}, "version": "5" },
    { "type": "direct", "tag": "direct" }
  ],
  "route": {
    "rules": [
      { "port": 53, "action": "hijack-dns" },
      { "ip_cidr": ["{{HOST}}/32"], "outbound": "direct" },
      { "ip_version": 6, "action": "reject", "no_drop": true }
    ],
    "final": "phone-socks5",
    "auto_detect_interface": true,
    "default_domain_resolver": "remote"
  }
}`

// localTemplate backs the "Browsers and most apps" (system proxy) and
// "Local port only" modes: a mixed (HTTP+SOCKS) inbound on 127.0.0.1 that
// forwards everything through the phone's SOCKS5 outbound. No TUN, no root.
const localTemplate = `{
  {{LOG}}
  "dns": {
    "servers": [
      { "type": "tcp", "tag": "remote", "server": "8.8.8.8", "detour": "phone-socks5" },
      { "type": "local", "tag": "local", "detour": "direct" }
    ],
    "rules": [ { "query_type": ["AAAA", "HTTPS"], "action": "predefined" } ],
    "final": "remote",
    "strategy": "ipv4_only"
  },
  "inbounds": [
    { "type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": {{LOCAL_PORT}} }
  ],
  "outbounds": [
    { "type": "socks", "tag": "phone-socks5", "server": "{{HOST}}", "server_port": {{PORT}}, "version": "5" },
    { "type": "direct", "tag": "direct" }
  ],
  "route": {
    "rules": [
      { "ip_cidr": ["{{HOST}}/32"], "outbound": "direct" }
    ],
    "final": "phone-socks5",
    "default_domain_resolver": "remote"
  }
}`
