package engine

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"
)

func options(mode Mode, platform string) Options {
	return Options{
		Host: "192.168.43.1", Port: 1080, Auth: socks5.Auth{User: "user", Pass: `pa"ss\`},
		Mode: mode, Platform: platform, LocalPort: 2080,
	}
}

func build(t *testing.T, o Options) object {
	t.Helper()
	b, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	var m object
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func first(m object, key string) object { return m[key].([]any)[0].(object) }

func TestTunnelConfigDoesNotLeak(t *testing.T) {
	for _, platform := range []string{"linux", "darwin", "windows"} {
		o := options(ModeTunnel, platform)
		o.Uplink = "wlan0"
		m := build(t, o)

		phone := first(m, "outbounds")
		if phone["type"] != "socks" || phone["server"] != o.Host || phone["username"] != o.Auth.User || phone["password"] != o.Auth.Pass {
			t.Errorf("%s: phone outbound = %v", platform, phone)
		}
		if phone["bind_interface"] != "wlan0" {
			t.Errorf("%s: the connection to the phone is not pinned", platform)
		}
		route := m["route"].(object)
		if route["final"] != "phone" {
			t.Errorf("%s: final route is %v", platform, route["final"])
		}
		want := []any{
			object{"port": 53.0, "action": "hijack-dns"},
			object{"ip_cidr": []any{o.Host + "/32"}, "action": "route", "outbound": "direct"},
			object{"ip_version": 6.0, "action": "reject", "no_drop": true},
		}
		if !reflect.DeepEqual(route["rules"], want) {
			t.Errorf("%s: rules = %v", platform, route["rules"])
		}
		dns := m["dns"].(object)
		servers := dns["servers"].([]any)
		if len(servers) != 1 || servers[0].(object)["detour"] != "phone" || dns["strategy"] != "ipv4_only" {
			t.Errorf("%s: DNS can leave outside the phone: %v", platform, dns)
		}
		tun := first(m, "inbounds")
		if tun["auto_route"] != true || tun["strict_route"] != true || len(tun["address"].([]any)) != 2 {
			t.Errorf("%s: tun = %v", platform, tun)
		}
		if _, named := tun["interface_name"]; named == (platform == "darwin") {
			t.Errorf("%s: interface_name present: %v", platform, named)
		}
		if _, half := tun["route_address"]; half != (platform == "windows") {
			t.Errorf("%s: route_address present: %v", platform, half)
		}
	}
}

func TestLocalConfigListensOnLoopbackOnly(t *testing.T) {
	m := build(t, options(ModeLocal, "linux"))
	if in := first(m, "inbounds"); in["type"] != "mixed" || in["listen"] != "127.0.0.1" || in["listen_port"] != 2080.0 {
		t.Errorf("inbound = %v", in)
	}
	if n := len(m["outbounds"].([]any)); n != 1 {
		t.Errorf("%d outbounds; the phone must be the only way out", n)
	}
}

// The engine offers only a login when it has one, which a phone without one refuses.
func TestNoLogin(t *testing.T) {
	for _, mode := range []Mode{ModeTunnel, ModeLocal} {
		o := options(mode, "linux")
		o.Auth = socks5.Auth{}
		phone := first(build(t, o), "outbounds")
		if _, user := phone["username"]; user || phone["password"] != nil {
			t.Errorf("%s: %v", mode, phone)
		}
	}
}

func TestBuildRejects(t *testing.T) {
	for name, change := range map[string]func(*Options){
		"host name":            func(o *Options) { o.Host = "example.com" },
		"empty host":           func(o *Options) { o.Host = "" },
		"zoned host":           func(o *Options) { o.Host = "fe80::1%en0" },
		"IPv6 in tunnel mode":  func(o *Options) { o.Host = "fd00::1" },
		"port zero":            func(o *Options) { o.Port = 0 },
		"port too big":         func(o *Options) { o.Port = 70000 },
		"no password":          func(o *Options) { o.Auth.Pass = "" },
		"unknown mode":         func(o *Options) { o.Mode = "system" },
		"local without a port": func(o *Options) { o.Mode, o.LocalPort = ModeLocal, 0 },
	} {
		o := options(ModeTunnel, "linux")
		change(&o)
		if _, err := Build(o); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
