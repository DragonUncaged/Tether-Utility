package discovery

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5test"
)

func mustCIDR(t *testing.T, s string) *net.IPNet {
	t.Helper()
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCandidatesFromSmallSubnet(t *testing.T) {
	n := mustCIDR(t, "192.168.43.0/29") // hosts .1 .. .6
	gw := net.ParseIP("192.168.43.1").To4()
	got := CandidatesFrom([]*net.IPNet{n}, gw, 0)
	if len(got) != 6 {
		t.Fatalf("got %d candidates: %v", len(got), got)
	}
	if got[0].String() != "192.168.43.1" {
		t.Errorf("gateway must come first, got %v", got[0])
	}
	// No network (.0) or broadcast (.7) addresses.
	for _, ip := range got {
		s := ip.String()
		if s == "192.168.43.0" || s == "192.168.43.7" {
			t.Errorf("network/broadcast address leaked into candidates: %s", s)
		}
	}
}

func TestCandidatesFromNarrowsWideNetwork(t *testing.T) {
	// A /16 must be narrowed to the /24 of its own address, not 65k hosts.
	n := mustCIDR(t, "10.0.0.5/16")
	got := CandidatesFrom([]*net.IPNet{n}, nil, 0)
	if len(got) != 254 {
		t.Fatalf("got %d candidates, want 254 (one /24)", len(got))
	}
	if got[0].String() != "10.0.0.1" || got[len(got)-1].String() != "10.0.0.254" {
		t.Errorf("range %v .. %v", got[0], got[len(got)-1])
	}
}

func TestCandidatesFromDedupesAndCaps(t *testing.T) {
	n1 := mustCIDR(t, "192.168.43.0/29")
	n2 := mustCIDR(t, "192.168.43.0/29") // duplicate network
	gw := net.ParseIP("192.168.43.1")
	got := CandidatesFrom([]*net.IPNet{n1, n2}, gw, 0)
	if len(got) != 6 {
		t.Fatalf("duplicates not removed: %d candidates", len(got))
	}

	big := mustCIDR(t, "192.168.1.0/24") // 254 hosts
	capped := CandidatesFrom([]*net.IPNet{big}, nil, 10)
	if len(capped) != 10 {
		t.Fatalf("limit not applied: %d", len(capped))
	}
}

func TestCandidatesSkipIPv6AndNil(t *testing.T) {
	n6 := mustCIDR(t, "fd00::/64")
	got := CandidatesFrom([]*net.IPNet{n6, nil}, nil, 0)
	if len(got) != 0 {
		t.Fatalf("IPv6 network produced candidates: %v", got)
	}
}

func TestParseProcNetRoute(t *testing.T) {
	sample := "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"eth0\t00000000\t0100A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
		"eth0\t0000A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n"
	gw := parseProcNetRoute([]byte(sample))
	if gw == nil || gw.String() != "192.168.0.1" {
		t.Fatalf("gateway = %v, want 192.168.0.1", gw)
	}
	if got := parseProcNetRoute([]byte("Iface\tDestination\n")); got != nil {
		t.Errorf("no default route should give nil, got %v", got)
	}
}

func TestScanFindsServer(t *testing.T) {
	srv, err := socks5test.Start("ok")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	_, port := srv.HostPort()

	targets := []net.IP{net.ParseIP("127.0.0.1").To4()}
	found, ok := Scan(context.Background(), targets, port, 500*time.Millisecond, 4)
	if !ok {
		t.Fatal("expected the fake server to be found")
	}
	if found.Host != "127.0.0.1" || found.Port != port {
		t.Errorf("found = %+v", found)
	}
}

func TestTellsWhetherALoginIsNeeded(t *testing.T) {
	here := net.IPv4(127, 0, 0, 1)
	for mode, login := range map[string]bool{"open": false, "ok": true} {
		srv, err := socks5test.Start(mode)
		if err != nil {
			t.Fatal(err)
		}
		defer srv.Close()
		_, port := srv.HostPort()
		if f, ok := Scan(t.Context(), []net.IP{here}, port, time.Second, 1); !ok || f.Login != login {
			t.Errorf("%s: scan found %+v, %v", mode, f, ok)
		}
		if f, ok := AtGateway(t.Context(), here, []int{1, port}, time.Second); !ok || f.Login != login || f.Port != port {
			t.Errorf("%s: at the gateway: %+v, %v", mode, f, ok)
		}
		if _, ok := AtGateway(t.Context(), here, []int{1}, time.Second); ok {
			t.Error("found something on a closed port")
		}
		if _, ok := AtGateway(t.Context(), nil, []int{port}, time.Second); ok {
			t.Error("found something without a gateway")
		}
	}
}

func TestParseRouteGet(t *testing.T) {
	out := "   route to: default\ndestination: default\n       mask: default\n    gateway: 192.168.43.1\n  interface: en0\n"
	if gw := parseRouteGet(out); gw.String() != "192.168.43.1" {
		t.Errorf("gateway = %v", gw)
	}
	for _, bad := range []string{"", "gateway: link#5", "gateway: 0.0.0.0", "gateway: fe80::1"} {
		if gw := parseRouteGet(bad); gw != nil {
			t.Errorf("%q gave %v", bad, gw)
		}
	}
}

func TestScanNotFound(t *testing.T) {
	// A port with nothing on it: reserve then close.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	targets := []net.IP{net.ParseIP("127.0.0.1").To4()}
	_, ok := Scan(context.Background(), targets, port, 300*time.Millisecond, 4)
	if ok {
		t.Fatal("nothing should be found on a closed port")
	}
}

func TestScanCancelled(t *testing.T) {
	// 127.0.0.1 with a silent server: scan must return when ctx is cancelled.
	srv, err := socks5test.Start("silent")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	_, port := srv.HostPort()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, ok := Scan(ctx, []net.IP{net.ParseIP("127.0.0.1").To4()}, port, 5*time.Second, 1)
	if ok {
		t.Fatal("silent server must not be found")
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("Scan ignored context cancellation (%v)", time.Since(start))
	}
}
