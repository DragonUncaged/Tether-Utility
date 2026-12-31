package probe_test

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/probe"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5test"
)

func TestProbeAcceptsSOCKS5(t *testing.T) {
	srv, err := socks5test.Start("ok")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	host, port := srv.HostPort()

	res := probe.Probe(context.Background(), host, port, time.Second)
	if !res.OK {
		t.Fatalf("expected OK, got %+v", res)
	}
	if res.Latency <= 0 {
		t.Errorf("latency = %v, want > 0", res.Latency)
	}
}

func TestProbeTellsOpenServersApart(t *testing.T) {
	for mode, want := range map[string]probe.Result{
		"ok":     {OK: true, AuthRequired: true},
		"open":   {OK: true},
		"noauth": {},
	} {
		srv, err := socks5test.Start(mode)
		if err != nil {
			t.Fatal(err)
		}
		host, port := srv.HostPort()
		res := probe.Probe(context.Background(), host, port, time.Second)
		srv.Close()
		if res.OK != want.OK || res.AuthRequired != want.AuthRequired {
			t.Errorf("%s: got %+v", mode, res)
		}
	}
}

func TestProbeRejectsNonSOCKS(t *testing.T) {
	srv, err := socks5test.Start("garbage")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	host, port := srv.HostPort()

	res := probe.Probe(context.Background(), host, port, time.Second)
	if res.OK {
		t.Fatalf("an HTTP responder must not count as a SOCKS5 server")
	}
	if !strings.Contains(res.Err, "SOCKS5") && !strings.Contains(res.Err, "closed") {
		t.Errorf("unexpected error text %q", res.Err)
	}
}

func TestProbeTimesOutOnSilentServer(t *testing.T) {
	srv, err := socks5test.Start("silent")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	host, port := srv.HostPort()

	start := time.Now()
	res := probe.Probe(context.Background(), host, port, 150*time.Millisecond)
	elapsed := time.Since(start)

	if res.OK {
		t.Fatalf("silent server must not count as OK")
	}
	if !strings.Contains(res.Err, "timed out") {
		t.Errorf("error should say timed out, got %q", res.Err)
	}
	if elapsed > 2*time.Second {
		t.Errorf("probe took %v; timeout was not enforced", elapsed)
	}
}

func TestProbeRefusedConnection(t *testing.T) {
	// Bind a port, then close it: connecting to it should be refused.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	ln.Close()

	res := probe.Probe(context.Background(), "127.0.0.1", addr.Port, 5*time.Second)
	if res.OK {
		t.Fatalf("closed port must not be OK")
	}
	if res.Unreached {
		t.Errorf("the address answered with a refusal: %+v", res)
	}
	if res.Err == "" {
		t.Errorf("expected an error message")
	}
}

func TestProbeHonoursCancelledContext(t *testing.T) {
	srv, err := socks5test.Start("silent")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	host, port := srv.HostPort()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res := probe.Probe(ctx, host, port, 5*time.Second)
	if res.OK {
		t.Fatalf("cancelled context must fail")
	}
}
