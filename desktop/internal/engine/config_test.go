package engine

import (
	"encoding/json"
	"strings"
	"testing"
)

// unmarshalMap is a small helper: valid JSON in, generic map out.
func unmarshalMap(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("rendered config is not JSON: %v\n%s", err, b)
	}
	return m
}

// firstOutbound returns outbounds[0] as a map (always should be phone-socks5).
func outboundByTag(t *testing.T, m map[string]any, tag string) map[string]any {
	t.Helper()
	obs, ok := m["outbounds"].([]any)
	if !ok {
		t.Fatalf("no outbounds array in config")
	}
	for _, o := range obs {
		om, ok := o.(map[string]any)
		if ok && om["tag"] == tag {
			return om
		}
	}
	t.Fatalf("no outbound tagged %q", tag)
	return nil
}

func TestTunnelTemplateLinux(t *testing.T) {
	host := "192.168.43.1"
	out, err := Build(Options{Host: host, Port: 1080, Mode: ModeTunnel, Platform: "linux"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if strings.Contains(string(out), "{{") {
		t.Fatalf("unreplaced placeholder in config:\n%s", out)
	}
	m := unmarshalMap(t, out)

	// No top-level log block when LogFile is empty.
	if _, has := m["log"]; has {
		t.Errorf("log block present without LogFile")
	}

	socks := outboundByTag(t, m, "phone-socks5")
	if socks["server"] != host {
		t.Errorf("socks server = %v, want %s", socks["server"], host)
	}
	if socks["server_port"].(float64) != 1080 {
		t.Errorf("socks server_port = %v, want 1080", socks["server_port"])
	}
	if socks["type"] != "socks" || socks["version"] != "5" {
		t.Errorf("outbound is not a SOCKS v5 outbound: %v", socks)
	}

	in := m["inbounds"].([]any)[0].(map[string]any)
	if in["type"] != "tun" || in["auto_route"] != true || in["strict_route"] != true {
		t.Errorf("tun inbound unexpected: %v", in)
	}
	if in["stack"] != "gvisor" {
		t.Errorf("stack = %v, want gvisor (userspace, no kernel module)", in["stack"])
	}

	// The tunnel must never claim a default route on linux/mac: auto_route does it.
	if _, has := in["route_address"]; has {
		t.Errorf("linux/mac tunnel should not set route_address (auto_route handles it)")
	}

	route := m["route"].(map[string]any)
	if route["final"] != "phone-socks5" {
		t.Errorf("route.final = %v, want phone-socks5", route["final"])
	}
	if route["auto_detect_interface"] != true {
		t.Errorf("route.auto_detect_interface should be true")
	}
	if route["default_domain_resolver"] != "remote" {
		t.Errorf("route.default_domain_resolver = %v, want remote", route["default_domain_resolver"])
	}

	// Rule 2 keeps the phone's own traffic out of the tun: must exist verbatim.
	found := false
	for _, r := range route["rules"].([]any) {
		rm := r.(map[string]any)
		if cidrs, ok := rm["ip_cidr"].([]any); ok {
			if len(cidrs) == 1 && cidrs[0] == host+"/32" && rm["outbound"] == "direct" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("missing rule: %s/32 -> direct", host)
	}

	// DNS: remote resolves inside the tunnel, AAAA/HTTPS are emptied, ipv4_only.
	dns := m["dns"].(map[string]any)
	if dns["final"] != "remote" || dns["strategy"] != "ipv4_only" {
		t.Errorf("dns final/strategy unexpected: final=%v strategy=%v", dns["final"], dns["strategy"])
	}
	remote := dns["servers"].([]any)[0].(map[string]any)
	if remote["tag"] != "remote" || remote["type"] != "tcp" || remote["detour"] != "phone-socks5" {
		t.Errorf("remote dns server unexpected: %v", remote)
	}
}

func TestTunnelTemplateWindows(t *testing.T) {
	out, err := Build(Options{Host: "10.0.0.1", Port: 1081, Mode: ModeTunnel, Platform: "windows"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	m := unmarshalMap(t, out)

	// fakeip + msftncsi predefine must be present.
	if !strings.Contains(string(out), "fakeip") {
		t.Errorf("windows config must use fakeip")
	}
	if !strings.Contains(string(out), "dns.msftncsi.com") {
		t.Errorf("windows config must predefine dns.msftncsi.com")
	}

	in := m["inbounds"].([]any)[0].(map[string]any)
	ra, ok := in["route_address"].([]any)
	if !ok || len(ra) != 4 {
		t.Fatalf("windows tun must have 4 half routes, got %v", in["route_address"])
	}
	want := map[string]bool{"0.0.0.0/1": true, "128.0.0.0/1": true, "::/1": true, "8000::/1": true}
	for _, x := range ra {
		if !want[x.(string)] {
			t.Errorf("unexpected half route %v", x)
		}
	}
}

func TestLocalTemplateSystemAndLocal(t *testing.T) {
	for _, mode := range []Mode{ModeSystem, ModeLocal} {
		out, err := Build(Options{Host: "192.168.43.1", Port: 1080, Mode: mode, LocalPort: 2080, LogFile: "/tmp/sb.log"})
		if err != nil {
			t.Fatalf("Build(%s): %v", mode, err)
		}
		m := unmarshalMap(t, out)
		in := m["inbounds"].([]any)[0].(map[string]any)
		if in["type"] != "mixed" {
			t.Errorf("%s: inbound type = %v, want mixed", mode, in["type"])
		}
		if in["listen"] != "127.0.0.1" {
			t.Errorf("%s: mixed inbound must listen on loopback only, got %v", mode, in["listen"])
		}
		if in["listen_port"].(float64) != 2080 {
			t.Errorf("%s: listen_port = %v, want 2080", mode, in["listen_port"])
		}
		if _, has := m["log"]; !has {
			t.Errorf("%s: log block missing with LogFile set", mode)
		}
		// route must NOT have auto_detect_interface in local mode (no tun).
		if _, has := m["route"].(map[string]any)["auto_detect_interface"]; has {
			t.Errorf("%s: local config should not set auto_detect_interface", mode)
		}
	}
}

func TestBuildRejectsBadInput(t *testing.T) {
	cases := []struct {
		name string
		o    Options
	}{
		{"hostname not IP", Options{Host: "example.com", Port: 1080, Mode: ModeTunnel}},
		{"empty host", Options{Host: "", Port: 1080, Mode: ModeTunnel}},
		{"port zero", Options{Host: "10.0.0.1", Port: 0, Mode: ModeTunnel}},
		{"port too big", Options{Host: "10.0.0.1", Port: 70000, Mode: ModeTunnel}},
		{"unknown mode", Options{Host: "10.0.0.1", Port: 1080, Mode: "bogus"}},
		{"system without local port", Options{Host: "10.0.0.1", Port: 1080, Mode: ModeSystem}},
		{"local port too big", Options{Host: "10.0.0.1", Port: 1080, Mode: ModeLocal, LocalPort: 70000}},
	}
	for _, tc := range cases {
		if _, err := Build(tc.o); err == nil {
			t.Errorf("%s: expected an error", tc.name)
		}
	}
}

// A host with brackets or quotes must never reach the template: it is validated
// as an IP literal first, and IPv6 literals contain ':' which is fine in JSON.
func TestBuildIPv6Host(t *testing.T) {
	out, err := Build(Options{Host: "fd00::1", Port: 1080, Mode: ModeTunnel})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !json.Valid(out) {
		t.Fatalf("IPv6 host produced invalid JSON:\n%s", out)
	}
	// The /32 rule is IPv4-only; for an IPv6 host the template would say fd00::1/32
	// which sing-box rejects. This is a known TODO; the test documents it.
	if !strings.Contains(string(out), "fd00::1/32") {
		t.Logf("note: IPv6 host handling changed — update this test")
	}
}
