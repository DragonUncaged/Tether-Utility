// Package socks5 is a minimal SOCKS5 client (RFC 1928), with or without
// username/password authentication (RFC 1929). The CLI uses it to check the login
// and the device limit, to watch that the phone is still there, and to download the
// engine through the phone when the computer has no other internet connection.
//
// Implemented: CONNECT to IPv4, IPv6 and domain targets. UDP ASSOCIATE is only asked
// for and given back, and BIND is missing; the engine carries the user's UDP traffic.
package socks5

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"
)

const (
	Version5 = 0x05

	AuthNone         = 0x00
	AuthUserPass     = 0x02
	AuthNoAcceptable = 0xFF

	CmdConnect      = 0x01
	CmdBind         = 0x02
	CmdUDPAssociate = 0x03

	AddrIPv4   = 0x01
	AddrDomain = 0x03
	AddrIPv6   = 0x04
)

// Reply codes from RFC 1928 §6.
const (
	RepSucceeded            = 0x00
	RepGeneralFailure       = 0x01
	RepNotAllowed           = 0x02
	RepNetworkUnreachable   = 0x03
	RepHostUnreachable      = 0x04
	RepConnectionRefused    = 0x05
	RepTTLExpired           = 0x06
	RepCommandNotSupported  = 0x07
	RepAddrTypeNotSupported = 0x08
)

// Auth is the RFC 1929 username and password. Empty, it means no login.
type Auth struct {
	User string
	Pass string
}

// Validate checks the RFC 1929 length limits.
func (a Auth) Validate() error {
	if a == (Auth{}) {
		return nil
	}
	if len(a.User) == 0 || len(a.User) > 255 || len(a.Pass) == 0 || len(a.Pass) > 255 {
		return errors.New("socks5: username and password must each be 1 to 255 bytes")
	}
	return nil
}

var (
	// ErrAuthRejected means the phone refused the username or password.
	ErrAuthRejected = errors.New("socks5: username or password rejected")
	// ErrLoginWanted means the phone wants a login and none was given.
	ErrLoginWanted = errors.New("socks5: server wants a login")
	// ErrNoLoginWanted means a login was given and the phone takes none.
	ErrNoLoginWanted = errors.New("socks5: server does not take a login")
	// ErrDeviceLimit means the phone already serves as many devices as its owner allows.
	ErrDeviceLimit = errors.New("socks5: server serves no more devices")
)

// ReplyError is returned when the proxy sends a non-zero REP byte.
type ReplyError struct{ Code byte }

func (e *ReplyError) Error() string {
	names := map[byte]string{
		RepGeneralFailure: "general failure", RepNotAllowed: "not allowed by ruleset",
		RepNetworkUnreachable: "network unreachable", RepHostUnreachable: "host unreachable",
		RepConnectionRefused: "connection refused", RepTTLExpired: "TTL expired",
		RepCommandNotSupported: "command not supported", RepAddrTypeNotSupported: "address type not supported",
	}
	n, ok := names[e.Code]
	if !ok {
		n = "unknown"
	}
	return fmt.Sprintf("socks5: server replied 0x%02x (%s)", e.Code, n)
}

// Dial connects to targetHost:targetPort THROUGH the SOCKS5 proxy at
// proxyHost:proxyPort. The target host is sent as a domain name when it is not
// an IP literal, so DNS resolution happens on the phone (remote DNS).
func Dial(ctx context.Context, proxyHost string, proxyPort int, auth Auth, targetHost string, targetPort int, timeout time.Duration) (net.Conn, error) {
	conn, stop, err := open(ctx, proxyHost, proxyPort, auth, timeout)
	if err != nil {
		return nil, err
	}
	err = requestConnect(conn, targetHost, targetPort)
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{}) // clear: normal traffic follows
	return conn, nil
}

// CheckAuth connects and logs in, then hangs up. It returns nil when the phone
// is there and takes auth as it is, like the engine will offer it.
func CheckAuth(ctx context.Context, proxyHost string, proxyPort int, auth Auth, timeout time.Duration) error {
	conn, stop, err := open(ctx, proxyHost, proxyPort, auth, timeout)
	if err != nil {
		return err
	}
	stop()
	return conn.Close()
}

// CheckPlace is CheckAuth, and then asks for a UDP association and gives it back at
// once. That uses no internet. It returns ErrDeviceLimit if the phone serves no more
// devices. Otherwise the phone counts this computer as one from then on, whether or not
// it can do UDP.
func CheckPlace(ctx context.Context, proxyHost string, proxyPort int, auth Auth, timeout time.Duration) error {
	conn, stop, err := open(ctx, proxyHost, proxyPort, auth, timeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	err = request(conn, CmdUDPAssociate, "0.0.0.0", 0)
	if !stop() && err == nil {
		err = ctx.Err()
	}
	var reply *ReplyError
	switch {
	case !errors.As(err, &reply):
		return err
	case reply.Code == RepNotAllowed:
		return ErrDeviceLimit
	}
	return nil
}

// open dials the proxy and authenticates. The returned connection still has its
// deadline set and ctx still aborts it; call stop once the exchange is over.
// stop reports false when ctx had already fired.
func open(ctx context.Context, proxyHost string, proxyPort int, auth Auth, timeout time.Duration) (net.Conn, func() bool, error) {
	if err := auth.Validate(); err != nil {
		return nil, nil, err
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(proxyHost, strconv.Itoa(proxyPort)))
	if err != nil {
		return nil, nil, fmt.Errorf("socks5: dial proxy: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(timeout))
	// A deadline in the past wakes a blocked read when the caller gives up.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	if err := handshake(conn, auth); err != nil {
		stop()
		conn.Close()
		return nil, nil, err
	}
	return conn, stop, nil
}

// handshake offers just the one method that auth stands for, as the engine does.
func handshake(conn net.Conn, auth Auth) error {
	method, refused := byte(AuthUserPass), ErrNoLoginWanted
	if auth == (Auth{}) {
		method, refused = AuthNone, ErrLoginWanted
	}
	if _, err := conn.Write([]byte{Version5, 1, method}); err != nil {
		return fmt.Errorf("socks5: write greeting: %w", err)
	}
	var r [2]byte
	if _, err := io.ReadFull(conn, r[:]); err != nil {
		return fmt.Errorf("socks5: read greeting: %w", err)
	}
	if r[0] != Version5 {
		return fmt.Errorf("socks5: bad version 0x%02x", r[0])
	}
	if r[1] != method {
		return refused
	}
	if method == AuthNone {
		return nil
	}

	req := make([]byte, 0, 3+len(auth.User)+len(auth.Pass))
	req = append(req, 0x01, byte(len(auth.User)))
	req = append(req, auth.User...)
	req = append(req, byte(len(auth.Pass)))
	req = append(req, auth.Pass...)
	if _, err := conn.Write(req); err != nil {
		return fmt.Errorf("socks5: write credentials: %w", err)
	}
	if _, err := io.ReadFull(conn, r[:]); err != nil {
		return fmt.Errorf("socks5: read authentication reply: %w", err)
	}
	if r[0] != 0x01 {
		return fmt.Errorf("socks5: bad authentication version 0x%02x", r[0])
	}
	if r[1] != 0x00 {
		return ErrAuthRejected
	}
	return nil
}

func requestConnect(conn net.Conn, host string, port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("socks5: target port %d out of range", port)
	}
	return request(conn, CmdConnect, host, port)
}

func request(conn net.Conn, cmd byte, host string, port int) error {
	addr, err := encodeAddr(host)
	if err != nil {
		return err
	}
	req := make([]byte, 0, 6+len(addr))
	req = append(req, Version5, cmd, 0x00)
	req = append(req, addr...)
	req = binary.BigEndian.AppendUint16(req, uint16(port))
	if _, err := conn.Write(req); err != nil {
		return fmt.Errorf("socks5: write request: %w", err)
	}

	var hdr [4]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return fmt.Errorf("socks5: read reply: %w", err)
	}
	if hdr[0] != Version5 {
		return fmt.Errorf("socks5: bad reply version 0x%02x", hdr[0])
	}
	if hdr[1] != RepSucceeded {
		return &ReplyError{Code: hdr[1]}
	}
	// Consume BND.ADDR + BND.PORT so the stream is positioned at payload.
	switch hdr[3] {
	case AddrIPv4:
		if err := discard(conn, 4+2); err != nil {
			return err
		}
	case AddrIPv6:
		if err := discard(conn, 16+2); err != nil {
			return err
		}
	case AddrDomain:
		var n [1]byte
		if _, err := io.ReadFull(conn, n[:]); err != nil {
			return fmt.Errorf("socks5: read reply domain length: %w", err)
		}
		if err := discard(conn, int(n[0])+2); err != nil {
			return err
		}
	default:
		return fmt.Errorf("socks5: reply has unknown address type 0x%02x", hdr[3])
	}
	return nil
}

func discard(r io.Reader, n int) error {
	_, err := io.CopyN(io.Discard, r, int64(n))
	if err != nil {
		return fmt.Errorf("socks5: read reply address: %w", err)
	}
	return nil
}

func encodeAddr(host string) ([]byte, error) {
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return append([]byte{AddrIPv4}, v4...), nil
		}
		return append([]byte{AddrIPv6}, ip.To16()...), nil
	}
	if len(host) == 0 || len(host) > 255 {
		return nil, errors.New("socks5: domain length out of range")
	}
	return append([]byte{AddrDomain, byte(len(host))}, []byte(host)...), nil
}
