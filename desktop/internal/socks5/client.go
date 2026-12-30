// Package socks5 is a minimal SOCKS5 client (RFC 1928) used by the desktop
// "verify the tunnel works" step, the conformance tests, and as the template
// for a full client.
//
// Implemented: no-auth handshake, CONNECT to IPv4 / IPv6 / DOMAIN targets.
// TODO(agent): UDP ASSOCIATE ("UDP over SOCKS"), BIND -> unsupported, RFC 1929
// user/password auth (the optional per-session token), and keepalive options.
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
func Dial(ctx context.Context, proxyHost string, proxyPort int, targetHost string, targetPort int, timeout time.Duration) (net.Conn, error) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(proxyHost, strconv.Itoa(proxyPort)))
	if err != nil {
		return nil, fmt.Errorf("socks5: dial proxy: %w", err)
	}

	// The handshake and request must not hang forever either.
	_ = conn.SetDeadline(time.Now().Add(timeout))

	if err := handshake(conn); err != nil {
		conn.Close()
		return nil, err
	}
	if err := requestConnect(conn, targetHost, targetPort); err != nil {
		conn.Close()
		return nil, err
	}

	_ = conn.SetDeadline(time.Time{}) // clear: normal traffic follows
	return conn, nil
}

func handshake(conn net.Conn) error {
	if _, err := conn.Write([]byte{Version5, 1, AuthNone}); err != nil {
		return fmt.Errorf("socks5: write greeting: %w", err)
	}
	var r [2]byte
	if _, err := io.ReadFull(conn, r[:]); err != nil {
		return fmt.Errorf("socks5: read greeting: %w", err)
	}
	if r[0] != Version5 {
		return fmt.Errorf("socks5: bad version 0x%02x", r[0])
	}
	if r[1] != AuthNone {
		return fmt.Errorf("socks5: server requires auth method 0x%02x", r[1])
	}
	return nil
}

func requestConnect(conn net.Conn, host string, port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("socks5: target port %d out of range", port)
	}
	addr, err := encodeAddr(host)
	if err != nil {
		return err
	}
	req := make([]byte, 0, 6+len(addr))
	req = append(req, Version5, CmdConnect, 0x00)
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
