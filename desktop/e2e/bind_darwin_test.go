package e2e

import (
	"net"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func bindTo(index int) func(string, string, syscall.RawConn) error {
	return func(_, _ string, c syscall.RawConn) error {
		var err error
		cerr := c.Control(func(fd uintptr) { err = unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, index) })
		if cerr != nil {
			return cerr
		}
		return err
	}
}

// phoneDial returns how the stand-in phone reaches the internet.
func phoneDial(_ *testing.T, d *net.Dialer) (dial func(network, addr string) (net.Conn, error), more func(*testing.T)) {
	return d.Dial, nil
}
