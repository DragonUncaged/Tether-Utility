//go:build darwin || windows

package e2e

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/netguard"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"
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

	dial, more := phoneDial(t, &net.Dialer{Control: bindTo(link.Index), Timeout: 10 * time.Second})
	phone, err := socks5test.Listen(socks5test.Options{
		Addr: netip.AddrPortFrom(own, 0).String(),
		Dial: func(network, addr string) (net.Conn, error) {
			c, err := dial(network, addr)
			if err != nil {
				t.Logf("the stand-in phone could not reach %s: %v", addr, err)
			}
			return c, err
		},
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
	const site = "http://example.com/"
	return &world{
		host: host, port: port,
		url:      site,
		viaPhone: func() bool { return cameThrough(phone, (&net.Dialer{}).DialContext, site) },
		more:     more,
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

// cameThrough loads a page and looks for that very connection among the ones the
// phone has made since. Whatever else uses the phone does not count.
func cameThrough(phone *socks5test.Server, dial func(ctx context.Context, network, addr string) (net.Conn, error), url string) bool {
	var to string
	client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			c, err := dial(ctx, network, addr)
			if err == nil {
				to = c.RemoteAddr().String()
			}
			return c, err
		},
	}}
	before := len(phone.Requests())
	if _, err := get(&client, url); err != nil {
		return false
	}
	for _, r := range phone.Requests()[before:] {
		if net.JoinHostPort(r.Host, strconv.Itoa(r.Port)) == to {
			return true
		}
	}
	return false
}

func TestCameThrough(t *testing.T) {
	need(t, "local")
	phone, err := socks5test.Start(socks5test.ModeOK)
	if err != nil {
		t.Fatal(err)
	}
	defer phone.Close()
	host, port := phone.HostPort()
	page := func() *url.URL {
		s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		t.Cleanup(s.Close)
		u, _ := url.Parse(s.URL)
		return u
	}
	target, other := page(), page()
	through := func(ctx context.Context, u *url.URL) (net.Conn, error) {
		p, _ := strconv.Atoi(u.Port())
		c, err := socks5.Dial(ctx, host, port, socks5.Auth{User: socks5test.User, Pass: socks5test.Pass}, u.Hostname(), p, 5*time.Second)
		return remote{c, u.Host}, err
	}
	if !cameThrough(phone, func(ctx context.Context, _, _ string) (net.Conn, error) { return through(ctx, target) }, target.String()) {
		t.Error("a page through the phone was not noticed")
	}
	// Older requests, and others at the same moment, say nothing about this one.
	if cameThrough(phone, func(ctx context.Context, network, addr string) (net.Conn, error) {
		if c, err := through(ctx, other); err == nil {
			c.Close()
		}
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}, target.String()) {
		t.Error("a direct page counts as one through the phone")
	}
}

// remote is a connection through the phone that names its real target, as one
// through the tunnel does.
type remote struct {
	net.Conn
	to string
}

func (r remote) RemoteAddr() net.Addr { a, _ := net.ResolveTCPAddr("tcp", r.to); return a }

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
