// Package probe does the one cheap network check the app needs to know whether
// a "TLU server" (the sharing phone) is listening: a TCP connect followed by a
// SOCKS5 greeting, expecting "no authentication".
//
// Used by: the connect flow (before opening a tunnel), discovery ("Search the
// network"), and the "is my phone still there" health check.
package probe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"
)

// Result is the outcome of one probe.
type Result struct {
	OK      bool          `json:"ok"`
	Latency time.Duration `json:"latency"`
	Err     string        `json:"error,omitempty"`
}

// Probe dials host:port, sends the SOCKS5 greeting (VER=5, NMETHODS=1,
// METHOD=no-auth) and requires the server to answer 05 00 within timeout.
// It never sends an auth method or a request, so it is harmless to a
// non-SOCKS service other than one TCP connection.
func Probe(ctx context.Context, host string, port int, timeout time.Duration) Result {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	start := time.Now()

	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return Result{Err: "dial: " + err.Error()}
	}
	defer conn.Close()

	// A probe must never hang the UI: bound the whole exchange...
	_ = conn.SetDeadline(time.Now().Add(timeout))

	// ...and let a cancelled context cut it short (the caller may cancel a scan
	// or close the window mid-probe). Setting a deadline in the past wakes up a
	// blocked Read without closing the socket under the reader.
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.SetDeadline(time.Now())
		case <-stop:
		}
	}()

	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return Result{Err: "write greeting: " + err.Error()}
	}

	var reply [2]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return Result{Err: clientErr(err, "read greeting reply")}
	}
	if reply[0] != 0x05 {
		return Result{Err: fmt.Sprintf("not a SOCKS5 server (version byte 0x%02x)", reply[0])}
	}
	if reply[1] != 0x00 {
		return Result{Err: fmt.Sprintf("SOCKS5 server wants an auth method (0x%02x)", reply[1])}
	}
	return Result{OK: true, Latency: time.Since(start)}
}

func clientErr(err error, what string) string {
	switch {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return what + ": connection closed by peer"
	case osIsTimeout(err):
		return what + ": timed out"
	}
	return what + ": " + err.Error()
}

func osIsTimeout(err error) bool {
	type timeout interface{ Timeout() bool }
	if t, ok := err.(timeout); ok {
		return t.Timeout()
	}
	return false
}
