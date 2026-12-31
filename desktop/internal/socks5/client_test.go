package socks5

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5test"
)

var good = Auth{User: socks5test.User, Pass: socks5test.Pass}

func TestEncodeAddr(t *testing.T) {
	b, err := encodeAddr("192.168.43.1")
	if err != nil || len(b) != 5 || b[0] != AddrIPv4 {
		t.Fatalf("IPv4 encode = % x, err=%v", b, err)
	}
	b, err = encodeAddr("example.com")
	if err != nil || b[0] != AddrDomain || int(b[1]) != len("example.com") || string(b[2:]) != "example.com" {
		t.Fatalf("domain encode = % x, err=%v", b, err)
	}
	b, err = encodeAddr("2001:db8::1")
	if err != nil || len(b) != 17 || b[0] != AddrIPv6 {
		t.Fatalf("IPv6 encode = % x, err=%v", b, err)
	}
	if _, err := encodeAddr(strings.Repeat("a", 256)); err == nil {
		t.Errorf("256-char domain must be rejected")
	}
	if _, err := encodeAddr(""); err == nil {
		t.Errorf("empty host must be rejected")
	}
}

// startEcho is a TCP server that echoes everything back.
func startEcho(t *testing.T) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); io.Copy(c, c) }()
		}
	}()
	a := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", a.Port
}

func TestDialThroughProxy(t *testing.T) {
	srv, err := socks5test.Start("ok")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	phost, pport := srv.HostPort()

	echoHost, echoPort := startEcho(t)

	conn, err := Dial(context.Background(), phost, pport, good, echoHost, echoPort, 2*time.Second)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "ping" {
		t.Fatalf("echo = %q, want ping", buf)
	}

	reqs := srv.Requests()
	if len(reqs) != 1 || reqs[0].Cmd != CmdConnect || reqs[0].Port != echoPort {
		t.Fatalf("server saw %+v", reqs)
	}
	if reqs[0].Host != echoHost {
		t.Errorf("target host = %q, want %q", reqs[0].Host, echoHost)
	}
}

// A hostname target must be sent as ATYP=DOMAIN (remote DNS on the phone).
func TestDialSendsDomainForHostnames(t *testing.T) {
	srv, err := socks5test.Start("refuse")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	phost, pport := srv.HostPort()

	_, err = Dial(context.Background(), phost, pport, good, "example.com", 443, 2*time.Second)
	var rep *ReplyError
	if !errors.As(err, &rep) {
		t.Fatalf("expected *ReplyError, got %v", err)
	}
	if rep.Code != RepNotAllowed {
		t.Errorf("code = 0x%02x, want 0x02", rep.Code)
	}
	reqs := srv.Requests()
	if len(reqs) != 1 || reqs[0].Host != "example.com" || reqs[0].Port != 443 {
		t.Fatalf("server saw %+v (expected domain example.com:443)", reqs)
	}
}

func TestAuthentication(t *testing.T) {
	for _, c := range []struct {
		name, mode string
		auth       Auth
		want       error
	}{
		{"right password", "ok", good, nil},
		{"wrong password", "ok", Auth{good.User, "nope"}, ErrAuthRejected},
		{"wrong user", "ok", Auth{"nope", good.Pass}, ErrAuthRejected},
		{"no login needed", "open", Auth{}, nil},
		{"no login given", "ok", Auth{}, ErrLoginWanted},
		{"login not wanted", "open", good, ErrNoLoginWanted},
		{"server with another method", "noauth", good, ErrNoLoginWanted},
	} {
		srv, err := socks5test.Start(c.mode)
		if err != nil {
			t.Fatal(err)
		}
		host, port := srv.HostPort()
		if err := CheckPlace(context.Background(), host, port, c.auth, 2*time.Second); !errors.Is(err, c.want) {
			t.Errorf("%s: CheckPlace = %v, want %v", c.name, err, c.want)
		}
		conn, err := Dial(context.Background(), host, port, c.auth, "127.0.0.1", 9, 2*time.Second)
		if c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s: Dial = %v, want %v", c.name, err, c.want)
		}
		if conn != nil {
			conn.Close()
		}
		srv.Close()
		if n := len(srv.Requests()); c.want != nil && n != 0 {
			t.Errorf("%s: %d requests got past the login", c.name, n)
		}
	}
	for _, a := range []Auth{{"u", ""}, {"", "p"}, {strings.Repeat("u", 256), "p"}} {
		if a.Validate() == nil {
			t.Errorf("Auth with lengths %d/%d was accepted", len(a.User), len(a.Pass))
		}
	}
}

// outgoing is the stand-in phone's way to the internet over UDP.
type outgoing struct {
	net.PacketConn
	sent   atomic.Int64
	closed chan struct{}
}

func (o *outgoing) WriteTo(b []byte, to net.Addr) (int, error) {
	o.sent.Add(1)
	return o.PacketConn.WriteTo(b, to)
}

func (o *outgoing) Close() error {
	defer close(o.closed)
	return o.PacketConn.Close()
}

func TestCheckPlace(t *testing.T) {
	for _, c := range []struct {
		name string
		mode string
		auth Auth
		full bool
		want error
	}{
		{"room, a login", socks5test.ModeOK, good, false, nil},
		{"room, no login", socks5test.ModeOpen, Auth{}, false, nil},
		{"no room, a login", socks5test.ModeOK, good, true, ErrDeviceLimit},
		{"no room, no login", socks5test.ModeOpen, Auth{}, true, ErrDeviceLimit},
		{"no room, a wrong password", socks5test.ModeOK, Auth{good.User, "nope"}, true, ErrAuthRejected},
	} {
		t.Run(c.name, func(t *testing.T) {
			udp := &outgoing{closed: make(chan struct{})}
			srv, err := socks5test.Listen(socks5test.Options{Mode: c.mode, Full: c.full, ListenPacket: func() (net.PacketConn, error) {
				p, err := net.ListenPacket("udp4", "127.0.0.1:0")
				udp.PacketConn = p
				return udp, err
			}})
			if err != nil {
				t.Fatal(err)
			}
			defer srv.Close()
			host, port := srv.HostPort()
			if err := CheckPlace(context.Background(), host, port, c.auth, 5*time.Second); !errors.Is(err, c.want) {
				t.Errorf("got %v, want %v", err, c.want)
			}
			if c.want != nil {
				return
			}
			select {
			case <-udp.closed:
			case <-time.After(5 * time.Second):
				t.Error("the association is still open")
			}
			if n := udp.sent.Load(); n != 0 {
				t.Errorf("the phone sent %d packets to the internet", n)
			}
			if reqs := srv.Requests(); len(reqs) != 1 || reqs[0].Cmd != CmdUDPAssociate {
				t.Errorf("the phone was asked for %+v", reqs)
			}
		})
	}

	// A phone that can do no UDP still lets this computer in.
	srv, err := socks5test.Listen(socks5test.Options{ListenPacket: func() (net.PacketConn, error) { return nil, errors.New("no socket") }})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	host, port := srv.HostPort()
	if err := CheckPlace(context.Background(), host, port, good, 5*time.Second); err != nil {
		t.Errorf("without UDP: %v", err)
	}
}

func TestDialStopsWhenCancelled(t *testing.T) {
	srv, err := socks5test.Start("silent")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	host, port := srv.HostPort()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := CheckPlace(ctx, host, port, good, 20*time.Second); err == nil {
		t.Fatal("a silent server passed")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v to notice the cancellation", d)
	}
}

func TestDialRejectsBadPort(t *testing.T) {
	srv, err := socks5test.Start("ok")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	phost, pport := srv.HostPort()

	if _, err := Dial(context.Background(), phost, pport, good, "127.0.0.1", 0, time.Second); err == nil {
		t.Fatal("port 0 must be rejected")
	}
}
