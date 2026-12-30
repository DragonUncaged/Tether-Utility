package e2e

import (
	"math/bits"
	"syscall"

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
