package e2e

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math/bits"
	"net"
	"net/http"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func bindTo(index int) func(string, string, syscall.RawConn) error {
	const ipUnicastIf = 31 // takes the index in network byte order
	return func(_, _ string, c syscall.RawConn) error {
		var err error
		cerr := c.Control(func(fd uintptr) {
			err = windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, ipUnicastIf, int(bits.ReverseBytes32(uint32(index))))
		})
		if cerr != nil {
			return cerr
		}
		return err
	}
}

// phoneDial returns how the stand-in phone reaches the internet, and a check for
// while the tunnel is up.
//
// The engine lets no other program on this computer use port 53 outside the
// tunnel, so that no lookup goes around the phone. A real phone is another
// device, but this one is a program here and would be cut off as well. It
// therefore passes on lookups over HTTPS, to the same resolver.
func phoneDial(t *testing.T, d *net.Dialer) (dial func(network, addr string) (net.Conn, error), more func(*testing.T)) {
	const resolver = "8.8.8.8:53"
	around := func() error {
		c, err := d.Dial("tcp", resolver)
		if err == nil {
			c.Close()
		}
		return err
	}
	if err := around(); err != nil {
		t.Fatalf("%s cannot be reached even without the tunnel, so this test could not tell who blocks it: %v", resolver, err)
	}
	lookups := lookupsOverHTTPS(t, d)
	dial = func(network, addr string) (net.Conn, error) {
		if addr == resolver {
			return net.Dial(network, lookups)
		}
		return d.Dial(network, addr)
	}
	return dial, func(t *testing.T) {
		if err := around(); !errors.Is(err, windows.WSAEACCES) {
			t.Errorf("a lookup around the phone is not blocked: %v", err)
		}
	}
}

// lookupsOverHTTPS starts a resolver for DNS over TCP that asks 8.8.8.8 over HTTPS.
func lookupsOverHTTPS(t *testing.T, d *net.Dialer) (addr string) {
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: d.DialContext}}
	answer := func(c net.Conn, size uint16) error {
		question := make([]byte, size)
		if _, err := io.ReadFull(c, question); err != nil {
			return err
		}
		resp, err := client.Post("https://8.8.8.8/dns-query", "application/dns-message", bytes.NewReader(question))
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			return errors.New(resp.Status)
		}
		_, err = c.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(b))), b...))
		return err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	t.Cleanup(func() { ln.Close(); wg.Wait() }) // by then the phone has closed its connections
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer c.Close()
				var size uint16
				for binary.Read(c, binary.BigEndian, &size) == nil {
					if err := answer(c, size); err != nil {
						t.Logf("a lookup over HTTPS failed: %v", err)
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().String()
}
