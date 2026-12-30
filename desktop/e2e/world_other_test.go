//go:build darwin || windows

package e2e

import (
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"runtime"
	"testing"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/netguard"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5test"
)

func playRole(string) {}

// Here the phone is part of the test itself. Its own traffic is tied to the real
// network interface, or it would go into the tunnel and back to the phone.
func newWorld(t *testing.T) *world {
	probe, err := net.Dial("udp", "8.8.8.8:53")
	if err != nil {
		t.Fatal(err)
	}
	own := probe.LocalAddr().(*net.UDPAddr).AddrPort().Addr()
	probe.Close()
	link := interfaceOf(t, own)

	phone, err := socks5test.Listen(socks5test.Options{
		Addr:   netip.AddrPortFrom(own, 0).String(),
		Dialer: net.Dialer{Control: bindTo(link.Index)},
		ListenPacket: func() (net.PacketConn, error) {
			return (&net.ListenConfig{Control: bindTo(link.Index)}).ListenPacket(t.Context(), "udp4", ":0")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(phone.Close)
	host, port := phone.HostPort()

	guard, err := netguard.New(runtime.GOOS, func(name string, args ...string) (string, error) {
		out, err := exec.Command(name, args...).Output()
		return string(out), err
	})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	return &world{
		host: host, port: port,
		url: "http://example.com/",
		viaPhone: func() bool {
			before := seen
			seen = len(phone.Requests())
			return seen > before
		},
		settings: func(t *testing.T) map[string]string {
			st, err := guard.Snapshot([]string{link.Name})
			if err != nil {
				t.Fatal(err)
			}
			out := map[string]string{}
			for _, l := range st.Links {
				out[l.Name] = fmt.Sprintf("%+v", l)
			}
			return out
		},
	}
}

func interfaceOf(t *testing.T, own netip.Addr) *net.Interface {
	links, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for i := range links {
		addrs, _ := links[i].Addrs()
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr() == own {
				return &links[i]
			}
		}
	}
	t.Fatalf("no interface has %v", own)
	return nil
}
