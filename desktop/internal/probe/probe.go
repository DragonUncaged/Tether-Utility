// Package probe is the cheap check for "is a sharing phone listening here": a
// TCP connect and a SOCKS5 greeting. It sends no credentials.
//
// The answer also tells whether the phone wants a login. It does not prove that this
// is the app: any SOCKS5 server answers like that.
package probe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"syscall"
	"time"
)

// Result is the outcome of one probe.
type Result struct {
	OK           bool          `json:"ok"`           // speaks SOCKS5
	AuthRequired bool          `json:"authRequired"` // wants a login
	Latency      time.Duration `json:"latency"`
	Err          string        `json:"error,omitempty"`
	// Unreached: nothing at that address answered. The phone may be gone, or the system
	// keeps this program from the local network, as macOS does.
	Unreached bool `json:"-"`
}

// Probe dials host:port and offers both "no authentication" and
// "username/password", so the answer shows which of the two the server insists
// on. It never sends a request, so all another kind of service sees is one short
// TCP connection.
func Probe(ctx context.Context, host string, port int, timeout time.Duration) Result {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	start := time.Now()

	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return Result{Err: "dial: " + err.Error(), Unreached: !errors.Is(err, syscall.ECONNREFUSED)}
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

	if _, err := conn.Write([]byte{0x05, 0x02, 0x00, 0x02}); err != nil {
		return Result{Err: "write greeting: " + err.Error()}
	}

	var reply [2]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return Result{Err: clientErr(err, "read greeting reply")}
	}
	if reply[0] != 0x05 {
		return Result{Err: fmt.Sprintf("not a SOCKS5 server (version byte 0x%02x)", reply[0])}
	}
	if reply[1] != 0x00 && reply[1] != 0x02 {
		return Result{Err: fmt.Sprintf("SOCKS5 server wants an unsupported login method (0x%02x)", reply[1])}
	}
	return Result{OK: true, AuthRequired: reply[1] == 0x02, Latency: time.Since(start)}
}

func clientErr(err error, what string) string {
	switch {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return what + ": connection closed by peer"
	case errors.Is(err, os.ErrDeadlineExceeded):
		return what + ": timed out"
	}
	return what + ": " + err.Error()
}
